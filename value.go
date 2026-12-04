package tzatziki

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/emersion/go-ical"
)

// localFormat is a DATE-TIME without a zone, as in a DTSTART.
const localFormat = "20060102T150405"

var offsetPattern = regexp.MustCompile(`^([+-])([01]\d|2[0-3])([0-5]\d)([0-5]\d)?$`)

// utcOffset reads a UTC-OFFSET property, such as TZOFFSETFROM, in seconds.
func utcOffset(component *ical.Component, name string) (int, error) {
	prop := component.Props.Get(name)
	if prop == nil {
		return 0, fmt.Errorf("definition has no %s", name)
	}
	match := offsetPattern.FindStringSubmatch(prop.Value)
	if match == nil {
		return 0, fmt.Errorf("read %s: bad offset", name)
	}
	hours, _ := strconv.Atoi(match[2])
	minutes, _ := strconv.Atoi(match[3])
	seconds, _ := strconv.Atoi(match[4])
	offset := hours*3600 + minutes*60 + seconds
	if match[1] == "-" {
		offset = -offset
	}
	return offset, nil
}

// offsetProp writes a UTC-OFFSET property.
func offsetProp(name string, seconds int) *ical.Prop {
	sign := '+'
	if seconds < 0 {
		sign, seconds = '-', -seconds
	}
	prop := ical.NewProp(name)
	prop.Value = fmt.Sprintf("%c%02d%02d", sign, seconds/3600, seconds%3600/60)
	if seconds%60 != 0 {
		prop.Value += fmt.Sprintf("%02d", seconds%60)
	}
	return prop
}
