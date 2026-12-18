package dtparse

import (
	"strings"
	"time"

	"github.com/jftuga/DateTimeMate/internal/wallclock"
)

// ParseWallClock parses zone-less input with a zone-less layout and places it
// in loc. A time skipped by a clock change is wallclock.ErrSkipped, and a date
// without a time of day means the start of that day.
func ParseWallClock(layout, source string, loc *time.Location) (time.Time, error) {
	wall, err := time.Parse(layout, source)
	if err != nil {
		return time.Time{}, err
	}
	if layoutHasClock(layout) {
		return wallclock.Exact(wall, loc)
	}
	return wallclock.StartOfDay(wall, loc)
}

// parseTimeToday parses a bare time of day as that time on now's date, in
// now's location.
func parseTimeToday(layout, source string, now time.Time) (time.Time, error) {
	t, err := time.Parse(layout, source)
	if err != nil {
		return time.Time{}, err
	}
	wall := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	return wallclock.Exact(wall, now.Location())
}

// layoutHasClock reports whether a layout reads a time of day: every such
// layout in this module has a 24-hour "15" or a 12-hour "3:" element.
func layoutHasClock(layout string) bool {
	return strings.Contains(layout, "15") || strings.Contains(layout, "3:")
}
