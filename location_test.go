package tzatziki

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

func readCalendar(t testing.TB, data []byte) *ical.Calendar {
	t.Helper()
	cal, err := ical.NewDecoder(bytes.NewReader(data)).Decode()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return cal
}

func fixture(t *testing.T, name string) *ical.Calendar {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".ics"))
	if err != nil {
		t.Fatal(err)
	}
	return readCalendar(t, data)
}

func vtimezone(t *testing.T, lines ...string) *ical.Component {
	t.Helper()
	text := strings.Join(append(append([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//tzatziki//test//EN"}, lines...), "END:VCALENDAR", ""), "\r\n")
	cal := readCalendar(t, []byte(text))
	if len(cal.Children) != 1 {
		t.Fatalf("want one component, got %d", len(cal.Children))
	}
	return cal.Children[0]
}

// offsetAt returns loc's offset in hours at the given UTC time.
func offsetAt(loc *time.Location, utc string) float64 {
	at, err := time.Parse(time.RFC3339, utc)
	if err != nil {
		panic(err)
	}
	_, offset := at.In(loc).Zone()
	return float64(offset) / 3600
}

func TestToLocationOutlookRules(t *testing.T) {
	// Outlook starts its yearly rules in 1601, past what rrule-go follows.
	cal := fixture(t, "vtimezone-outlook")

	loc, err := ToLocation(cal.Children[0])
	if err != nil {
		t.Fatal(err)
	}

	tests := map[string]float64{
		"2026-03-29T00:59:59Z": 1,
		"2026-03-29T01:00:00Z": 2,
		"2026-10-25T00:59:59Z": 2,
		"2026-10-25T01:00:00Z": 1,
		"1950-07-01T00:00:00Z": 2,
		"2099-07-01T00:00:00Z": 2,
	}
	for at, want := range tests {
		if got := offsetAt(loc, at); got != want {
			t.Errorf("at %s offset = %v, want %v", at, got, want)
		}
	}
	if loc.String() != "" {
		t.Errorf("name = %q, want none", loc.String())
	}
}

func TestToLocationFixedOffset(t *testing.T) {
	loc, err := ToLocation(fixture(t, "vtimezone-fixed").Children[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{"1960-01-01T00:00:00Z", "2026-11-10T00:00:00Z"} {
		if got := offsetAt(loc, at); got != 5.5 {
			t.Errorf("at %s offset = %v", at, got)
		}
	}
}

func TestToLocationRDATEAndUNTIL(t *testing.T) {
	component := vtimezone(t,
		"BEGIN:VTIMEZONE", "TZID:Test/Rules",
		"BEGIN:STANDARD", "DTSTART:20001029T030000", "TZOFFSETFROM:+0200", "TZOFFSETTO:+0100",
		"RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10;UNTIL=20021027T010000Z", "END:STANDARD",
		"BEGIN:DAYLIGHT", "DTSTART:20000326T020000", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0200",
		"RDATE:20010325T020000,20020331T020000", "END:DAYLIGHT",
		"END:VTIMEZONE")

	loc, err := ToLocation(component)
	if err != nil {
		t.Fatal(err)
	}

	tests := map[string]float64{
		"2002-10-27T00:59:59Z": 2,
		"2002-10-27T01:00:00Z": 1, // UNTIL is the UTC time of the last change.
		"2002-07-01T00:00:00Z": 2,
		"2003-07-01T00:00:00Z": 1, // No RDATE for 2003.
	}
	for at, want := range tests {
		if got := offsetAt(loc, at); got != want {
			t.Errorf("at %s offset = %v, want %v", at, got, want)
		}
	}
}

func TestToLocationOffsetBeforeFirstChange(t *testing.T) {
	earliest := []string{"BEGIN:STANDARD", "DTSTART:00010101T000000", "TZOFFSETFROM:+0000", "TZOFFSETTO:+0100", "END:STANDARD"}
	later := []string{"BEGIN:DAYLIGHT", "DTSTART:19700101T000000", "TZOFFSETFROM:+0300", "TZOFFSETTO:+0200", "END:DAYLIGHT"}
	for _, observances := range [][]string{slices.Concat(earliest, later), slices.Concat(later, earliest)} {
		loc, err := ToLocation(vtimezone(t, slices.Concat([]string{"BEGIN:VTIMEZONE", "TZID:Test/Year1"}, observances, []string{"END:VTIMEZONE"})...))
		if err != nil {
			t.Fatal(err)
		}
		if _, offset := time.Date(0, 6, 1, 0, 0, 0, 0, time.UTC).In(loc).Zone(); offset != 0 {
			t.Errorf("offset before the first change = %d, want the earliest change's TZOFFSETFROM", offset)
		}
	}
}

func TestToLocationRulesBefore1900(t *testing.T) {
	component := vtimezone(t,
		"BEGIN:VTIMEZONE", "TZID:Test/Old",
		"BEGIN:STANDARD", "DTSTART:18011001T030000", "TZOFFSETFROM:+0200", "TZOFFSETTO:+0100",
		"RRULE:FREQ=YEARLY;BYMONTH=10;BYMONTHDAY=1", "END:STANDARD",
		// Summer time every other year from 1801, so in odd years.
		"BEGIN:DAYLIGHT", "DTSTART:18010401T020000", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0200",
		"RRULE:FREQ=YEARLY;INTERVAL=2;BYMONTH=4;BYMONTHDAY=1", "END:DAYLIGHT",
		// Three years at +03:00, all before 1900.
		"BEGIN:DAYLIGHT", "DTSTART:18500601T020000", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0300",
		"RRULE:FREQ=YEARLY;COUNT=3", "END:DAYLIGHT",
		"END:VTIMEZONE")

	loc, err := ToLocation(component)
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]float64{
		"2025-07-01T00:00:00Z": 2,
		"2026-07-01T00:00:00Z": 1,
		"1901-07-01T00:00:00Z": 2,
		"1902-07-01T00:00:00Z": 1,
		"1851-07-01T00:00:00Z": 3,
	}
	for at, want := range tests {
		if got := offsetAt(loc, at); got != want {
			t.Errorf("at %s offset = %v, want %v", at, got, want)
		}
	}
}

func TestToLocationRefusesBadDefinitions(t *testing.T) {
	standard := func(lines ...string) *ical.Component {
		return vtimezone(t, append(append([]string{"BEGIN:VTIMEZONE", "TZID:Broken", "BEGIN:STANDARD"}, lines...), "END:STANDARD", "END:VTIMEZONE")...)
	}
	tests := []struct {
		name      string
		component *ical.Component
		want      string
	}{
		{"nil", nil, "not a VTIMEZONE"},
		{"another component", ical.NewComponent(ical.CompEvent), "not a VTIMEZONE"},
		{"no observances", vtimezone(t, "BEGIN:VTIMEZONE", "TZID:Empty", "END:VTIMEZONE"), "no observances"},
		{"no offsets", standard("DTSTART:19700101T000000"), "TZOFFSETFROM"},
		{"bad offset", standard("DTSTART:19700101T000000", "TZOFFSETFROM:+0100", "TZOFFSETTO:soon"), "bad offset"},
		{"offset past 59 minutes", standard("DTSTART:19700101T000000", "TZOFFSETFROM:+0100", "TZOFFSETTO:+999999"), "bad offset"},
		{"no start", standard("TZOFFSETFROM:+0100", "TZOFFSETTO:+0100"), "DTSTART"},
		{"bad start", standard("DTSTART:yesterday", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0100"), "DTSTART"},
		{"bad RDATE", standard("DTSTART:19700101T000000", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0100", "RDATE:soon"), "RDATE"},
		{"bad RRULE", standard("DTSTART:19700101T000000", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0100", "RRULE:FREQ=SOMETIMES"), "RRULE"},
		// rrule-go panics while it starts this rule: there is no 20th Saturday in October.
		{"RRULE that can't start", standard("DTSTART:19700101T000000", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0100", "RRULE:FREQ=YEARLY;BYDAY=20SA;BYMONTH=10"), "RRULE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ToLocation(tt.component)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestToLocationRefusesRuleThatRepeatsTooOften(t *testing.T) {
	rule := func(rrule string) []string {
		return []string{"BEGIN:STANDARD", "DTSTART:19000101T000000", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0200", "RRULE:" + rrule, "END:STANDARD"}
	}
	monthly := rule("FREQ=YEARLY;BYMONTH=1,2,3,4,5,6,7,8,9,10,11,12")
	tests := map[string][]string{
		"one rule every second":     rule("FREQ=SECONDLY"),
		"one yearly rule every day": rule("FREQ=YEARLY;BYMONTH=1,2,3,4,5,6,7,8,9,10,11,12;BYMONTHDAY=1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28"),
		// Each rule is under the limit, but together they are over it.
		"three rules for every month": slices.Concat(monthly, monthly, monthly),
		// Each makes rrule-go search to the year 9999 without finding a change.
		"50 rules that never match": slices.Concat(slices.Repeat([][]string{rule("FREQ=MINUTELY;BYMONTH=2;BYMONTHDAY=30")}, 50)...),
		"101 rules":                 slices.Concat(slices.Repeat([][]string{rule("FREQ=YEARLY;COUNT=1")}, 101)...),
	}
	for name, observances := range tests {
		t.Run(name, func(t *testing.T) {
			component := vtimezone(t, slices.Concat([]string{"BEGIN:VTIMEZONE", "TZID:Hostile"}, observances, []string{"END:VTIMEZONE"})...)

			started := time.Now()
			_, err := ToLocation(component)

			if !errors.Is(err, ErrRuleTooExpensive) || !strings.Contains(err.Error(), "Hostile") {
				t.Errorf("err = %v, want ErrRuleTooExpensive naming the zone", err)
			}
			if elapsed := time.Since(started); elapsed > 5*time.Second {
				t.Errorf("took %s", elapsed)
			}
		})
	}
}
