package tzatziki

import (
	"errors"
	"fmt"
	"time"

	"github.com/emersion/go-ical"
)

// maxWalkSteps stops the walk if a zone were ever to loop. A zone takes
// about three steps a year, so this covers thousands of years.
const maxWalkSteps = 10000

type zoneState struct {
	name   string
	offset int
	dst    bool
}

func stateAt(at time.Time) zoneState {
	name, offset := at.Zone()
	return zoneState{name, offset, at.IsDST()}
}

// FromLocation returns the VTIMEZONE for loc that RFC 5545 asks for beside any
// TZID. Its TZID is loc's name. It lists the zone's real clock changes from
// from up to until, one observance each, so no recurrence rule has to be
// inferred. The first observance only fixes the offset in force at from, which
// is cut to the second.
//
// The names "Local", "localtime" and "", which [LoadLocation] refuses, are an
// error, because a reader can't tell which zone they mean. [time.Local] has
// the first, and a Location from [ToLocation] the last. Load the zone by its
// IANA name instead, or pass on the definition it was read from.
//
// A reader that has only this definition keeps the last offset after until.
// Choose a range that covers every time written in the zone.
func FromLocation(loc *time.Location, from, until time.Time) (*ical.Component, error) {
	if loc == nil {
		return nil, errors.New("tzatziki: no location")
	}
	if refusedName(loc.String()) {
		return nil, fmt.Errorf("tzatziki: location %q has no name a TZID can carry", loc)
	}
	first := from.In(loc).Truncate(time.Second)
	if !until.After(first) {
		return nil, errors.New("tzatziki: until must be after from")
	}

	vtz := ical.NewComponent(ical.CompTimezone)
	vtz.Props.SetText(ical.PropTimezoneID, loc.String())

	previous := stateAt(first)
	vtz.Children = append(vtz.Children, observance(first, previous, previous))
	at := first
	for range maxWalkSteps {
		_, next := at.ZoneBounds()
		if !next.IsZero() && !next.After(at) {
			// Past the last year in the zone's data, Go answers from a rule, and on the
			// last day of a leap year its bound lies before the time asked about.
			// Moving on an hour gets out of that day, but the clocks can change in
			// that hour, so the exact second is searched for.
			later := at.Add(time.Hour)
			if stateAt(later) == previous {
				at = later
				continue
			}
			next = firstChange(at, later)
		}
		if next.IsZero() || !next.Before(until) {
			return vtz, nil
		}
		// The same rule answers with the end of the year when nothing changes then.
		if state := stateAt(next); state != previous {
			vtz.Children = append(vtz.Children, observance(next, previous, state))
			previous = state
		}
		at = next
	}
	return nil, fmt.Errorf("tzatziki: time zone %s has too many clock changes, use a shorter range", loc)
}

// firstChange returns the first second after from at which the zone is no longer
// as it is at from. The zone must have changed by until.
func firstChange(from, until time.Time) time.Time {
	before := stateAt(from)
	for until.Sub(from) > time.Second {
		middle := from.Add(until.Sub(from) / 2).Truncate(time.Second)
		if stateAt(middle) == before {
			from = middle
		} else {
			until = middle
		}
	}
	return until
}

// observance describes the zone from the instant at, where it changes from one
// state to another. Its DTSTART is in the offset before it, as RFC 5545 says.
func observance(at time.Time, from, to zoneState) *ical.Component {
	kind := ical.CompTimezoneStandard
	if to.dst {
		kind = ical.CompTimezoneDaylight
	}
	component := ical.NewComponent(kind)
	start := ical.NewProp(ical.PropDateTimeStart)
	start.Value = at.In(time.FixedZone("", from.offset)).Format(localFormat)
	component.Props.Set(start)
	component.Props.Set(offsetProp(ical.PropTimezoneOffsetFrom, from.offset))
	component.Props.Set(offsetProp(ical.PropTimezoneOffsetTo, to.offset))
	component.Props.SetText(ical.PropTimezoneName, to.name)
	return component
}
