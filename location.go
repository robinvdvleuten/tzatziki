package tzatziki

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

// maxTransitions bounds what a VTIMEZONE, which may come from strangers,
// expands to. Outlook starts its rules in 1601, which takes at most 200 yearly
// steps once moved to 1900.
const maxTransitions = 5000

// maxRules bounds how many observances may repeat by RRULE. A yearly rule that
// never matches, such as every 30 February, makes rrule-go search up to the
// year 9999, which takes about 15 ms. Real zones need a handful of rules.
const maxRules = 100

// A rule in a definition is expanded over these years only. Before and after,
// the nearest offset holds.
var (
	zoneRulesStart = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	zoneRulesEnd   = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
)

// ErrRuleTooExpensive means a definition's rules cost too much to expand: a
// rule repeats more often than once a year, the definition has more than 100
// rules, or they expand to more than a few thousand changes.
var ErrRuleTooExpensive = errors.New("time zone rules too expensive to expand")

type zoneTransition struct {
	at     time.Time
	from   int
	offset int
	isDST  bool
}

// ToLocation turns a VTIMEZONE into a real Location, so that times in it keep
// their wall clock across clock changes just like in a named zone. Its name is
// empty, because a definition has no IANA name.
//
// Observances may repeat by RDATE, and by a yearly RRULE, the only kind
// Outlook, libical and tzurl write. A rule is followed from 1900 to 2100, so
// one that starts in 1601, as Outlook writes them, works. A definition fails
// with [ErrRuleTooExpensive] if a rule repeats more often than yearly, if it
// has more than 100 rules, or if it expands to more than a few thousand
// changes.
func ToLocation(component *ical.Component) (*time.Location, error) {
	if component == nil || component.Name != ical.CompTimezone {
		return nil, errors.New("tzatziki: not a VTIMEZONE")
	}
	loc, err := location(component)
	if err != nil {
		tzid := ""
		if prop := component.Props.Get(ical.PropTimezoneID); prop != nil {
			tzid = prop.Value
		}
		return nil, fmt.Errorf("tzatziki: time zone %q: %w", tzid, err)
	}
	return loc, nil
}

func location(component *ical.Component) (*time.Location, error) {
	var transitions []zoneTransition
	rules := 0
	for _, child := range component.Children {
		if child.Name != ical.CompTimezoneStandard && child.Name != ical.CompTimezoneDaylight {
			continue
		}
		if child.Props.Get(ical.PropRecurrenceRule) != nil {
			if rules++; rules > maxRules {
				return nil, ErrRuleTooExpensive
			}
		}
		from, err := utcOffset(child, ical.PropTimezoneOffsetFrom)
		if err != nil {
			return nil, err
		}
		to, err := utcOffset(child, ical.PropTimezoneOffsetTo)
		if err != nil {
			return nil, err
		}
		onsets, err := observanceOnsets(child, from)
		if err != nil {
			return nil, err
		}
		for _, onset := range onsets {
			at := onset.Add(-time.Duration(from) * time.Second)
			transitions = append(transitions, zoneTransition{at, from, to, child.Name == ical.CompTimezoneDaylight})
		}
		if len(transitions) > maxTransitions {
			return nil, ErrRuleTooExpensive
		}
	}
	if len(transitions) == 0 {
		return nil, errors.New("definition has no observances")
	}
	slices.SortStableFunc(transitions, func(a, b zoneTransition) int { return a.at.Compare(b.at) })

	data, err := encodeTZif(transitions[0].from, transitions)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocationFromTZData("", data)
	if err != nil {
		return nil, fmt.Errorf("build definition: %w", err)
	}
	return loc, nil
}

// observanceOnsets returns when an observance starts, as wall clock times
// held in UTC.
func observanceOnsets(component *ical.Component, from int) ([]time.Time, error) {
	prop := component.Props.Get(ical.PropDateTimeStart)
	if prop == nil {
		return nil, errors.New("definition has no DTSTART")
	}
	start, err := time.ParseInLocation(localFormat, prop.Value, time.UTC)
	if err != nil {
		return nil, fmt.Errorf("read definition's DTSTART: %w", err)
	}
	onsets := []time.Time{start}

	for _, prop := range component.Props.Values(ical.PropRecurrenceDates) {
		for value := range strings.SplitSeq(prop.Value, ",") {
			at, err := time.ParseInLocation(localFormat, value, time.UTC)
			if err != nil {
				return nil, fmt.Errorf("read definition's RDATE: %w", err)
			}
			onsets = append(onsets, at)
		}
	}

	if prop := component.Props.Get(ical.PropRecurrenceRule); prop != nil {
		instances, err := ruleOnsets(prop.Value, start, from)
		if err != nil {
			return nil, err
		}
		onsets = append(onsets, instances...)
	}
	// rrule-go also gives DTSTART as the rule's first instance, and the TZif
	// format wants each transition once.
	slices.SortFunc(onsets, time.Time.Compare)
	return slices.CompactFunc(onsets, time.Time.Equal), nil
}

// ruleOnsets returns the instances of an observance's RRULE up to 2100. rrule-go
// panics on some rules it accepted, both when it starts and while it iterates,
// such as one starting in the year 0 or asking for the 20th Saturday of a
// month. Rules come from strangers, so a panic becomes an error.
func ruleOnsets(value string, start time.Time, from int) (onsets []time.Time, err error) {
	option, err := rrule.StrToROptionInLocation(value, time.UTC)
	if err != nil {
		return nil, fmt.Errorf("read definition's RRULE: %w", err)
	}
	// rrule-go looks for a rule's next instance one period at a time up to the
	// year 9999, so a rule that never matches costs seconds when it is minutely.
	if option.Freq != rrule.YEARLY {
		return nil, ErrRuleTooExpensive
	}
	// rrule-go stops without a word once a rule has run for 292 years, and Outlook
	// starts its rules in 1601. A rule without COUNT gives the same transitions
	// from a start moved on by whole intervals.
	option.Dtstart = start
	if start.Before(zoneRulesStart) && option.Count == 0 {
		interval := max(option.Interval, 1)
		option.Dtstart = start.AddDate((zoneRulesStart.Year()-start.Year())/interval*interval, 0, 0)
	}
	if !option.Until.IsZero() {
		// UNTIL is true UTC here, while the onsets are wall clock times.
		option.Until = option.Until.Add(time.Duration(from) * time.Second)
	}
	rule, err := rrule.NewRRule(*option)
	if err != nil {
		return nil, fmt.Errorf("read definition's RRULE: %w", err)
	}

	defer func() {
		if recover() != nil {
			onsets, err = nil, errors.New("read definition's RRULE: the rule can't be worked out")
		}
	}()
	next := rule.Iterator()
	for range maxTransitions {
		at, ok := next()
		if !ok || at.After(zoneRulesEnd) {
			return onsets, nil
		}
		onsets = append(onsets, at)
	}
	return nil, ErrRuleTooExpensive
}

// encodeTZif writes the format time.LoadLocationFromTZData reads (RFC 9636).
// The standard library has no other way to make a Location with transitions.
func encodeTZif(firstOffset int, transitions []zoneTransition) ([]byte, error) {
	type zoneType struct {
		offset int
		isDST  bool
	}
	types := []zoneType{{offset: firstOffset}}
	indexes := make([]byte, len(transitions))
	for i, transition := range transitions {
		zone := zoneType{transition.offset, transition.isDST}
		index := slices.Index(types, zone)
		if index < 0 {
			if len(types) > 255 {
				return nil, errors.New("definition has too many offsets")
			}
			index = len(types)
			types = append(types, zone)
		}
		indexes[i] = byte(index) //nolint:gosec // Limited to 255 just above.
	}

	var out bytes.Buffer
	header := func(transitionCount, typeCount, charCount uint32) {
		out.WriteString("TZif2")
		out.Write(make([]byte, 15))
		for _, count := range []uint32{0, 0, 0, transitionCount, typeCount, charCount} {
			_ = binary.Write(&out, binary.BigEndian, count)
		}
	}
	// Version 2 keeps a block of 32-bit data first, which readers skip. It stays
	// empty because Outlook's transitions start in 1601.
	header(0, 0, 0)
	header(uint32(len(transitions)), uint32(len(types)), 1) //nolint:gosec // Bounded by the caps above.
	for _, transition := range transitions {
		_ = binary.Write(&out, binary.BigEndian, transition.at.Unix())
	}
	out.Write(indexes)
	for _, zone := range types {
		_ = binary.Write(&out, binary.BigEndian, int32(zone.offset)) //nolint:gosec // Limited by the offset pattern.
		isDST := byte(0)
		if zone.isDST {
			isDST = 1
		}
		out.Write([]byte{isDST, 0})
	}
	out.WriteByte(0) // The one empty abbreviation that every type points at.
	return out.Bytes(), nil
}
