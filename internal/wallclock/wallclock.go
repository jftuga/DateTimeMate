// Package wallclock converts the date and time shown on a clock into an
// instant in a location. time.Date does this too, but it silently returns a
// different time when a clock change skips the one requested, and it does not
// say which instant it returns when a clock change repeats it.
package wallclock

import (
	"errors"
	"fmt"
	"time"
)

// ErrSkipped reports a date or time that never occurs in its location because
// the clocks were moved forward past it, such as 02:30 on the day daylight
// saving time starts.
var ErrSkipped = errors.New("a clock change skips this time")

// Fields returns a UTC time with t's date and time of day, so that calendar
// arithmetic and comparisons are unaffected by clock changes.
func Fields(t time.Time) time.Time {
	return dateIn(t, time.UTC)
}

// Exact returns the instant at which clocks in loc show wall's date and time,
// ignoring wall's own location, or ErrSkipped if they never do.
func Exact(wall time.Time, loc *time.Location) (time.Time, error) {
	t := dateIn(wall, loc)
	if !sameFields(t, wall) {
		return time.Time{}, skippedError(wall.Format(time.DateTime), loc)
	}
	return t, nil
}

// Forward is Exact, except that a skipped time becomes the first time after
// the clock change that skipped it.
func Forward(wall time.Time, loc *time.Location) time.Time {
	t := dateIn(wall, loc)
	if sameFields(t, wall) {
		return t
	}
	// time.Date lands on one side of the clock change, which therefore ends or
	// begins the zone period t is in
	start, end := t.ZoneBounds()
	if Fields(t).Before(Fields(wall)) {
		return end
	}
	return start
}

// StartOfDay returns the first instant of wall's date in loc, given wall at
// midnight: later than 00:00 where the clocks skip midnight, and the first of
// two midnights where they go back over it. It returns ErrSkipped when the
// whole date is skipped, as 2011-12-30 was in Samoa.
func StartOfDay(wall time.Time, loc *time.Location) (time.Time, error) {
	t := firstOccurrence(Forward(wall, loc))
	if t.Format(time.DateOnly) != wall.Format(time.DateOnly) {
		return time.Time{}, skippedError(wall.Format(time.DateOnly), loc)
	}
	return t, nil
}

// firstOccurrence returns the earlier of the two instants that show t's fields
// when the clocks went back over them shortly before t, and otherwise t.
func firstOccurrence(t time.Time) time.Time {
	change, _ := t.ZoneBounds()
	if change.IsZero() {
		return t
	}
	_, offset := t.Zone()
	_, previous := change.Add(-time.Nanosecond).Zone()
	earlier := t.Add(time.Duration(offset-previous) * time.Second)
	if earlier.Before(change) && sameFields(earlier, t) {
		return earlier
	}
	return t
}

// dateIn applies wall's date and time fields to loc without validating them.
func dateIn(wall time.Time, loc *time.Location) time.Time {
	return time.Date(wall.Year(), wall.Month(), wall.Day(), wall.Hour(), wall.Minute(), wall.Second(), wall.Nanosecond(), loc)
}

// sameFields reports whether two times show the same date and time of day.
func sameFields(a, b time.Time) bool {
	return Fields(a).Equal(Fields(b))
}

// skippedError describes the skipped date or time and where it was skipped.
func skippedError(skipped string, loc *time.Location) error {
	zone := loc.String()
	if loc == time.Local {
		zone = "the local time zone"
	}
	return fmt.Errorf("%w: %s does not exist in %s", ErrSkipped, skipped, zone)
}
