package wallclock

import (
	"errors"
	"testing"
	"time"
	_ "time/tzdata"
)

// TestClockChanges checks both sides of every clock change from 1970 to 2037
// in zones chosen for unusual rules, using the zone data as the reference.
func TestClockChanges(t *testing.T) {
	zones := []string{"America/New_York", "America/Santiago", "America/Havana", "America/Sao_Paulo", "Africa/Cairo", "Africa/Casablanca", "Asia/Beirut", "Asia/Kathmandu", "Australia/Lord_Howe", "Europe/Dublin", "Pacific/Apia", "Pacific/Kiritimati"}
	last := time.Date(2038, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, name := range zones {
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		gaps := 0
		for at := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).In(loc); ; {
			_, change := at.ZoneBounds()
			if change.IsZero() || change.After(last) {
				break
			}
			_, before := change.Add(-time.Second).Zone()
			_, after := change.Zone()
			if got, err := Exact(Fields(change), loc); err != nil || !sameFields(got, change) {
				t.Errorf("%s: time after the change at %v: got %v, %v", name, change, got, err)
			}
			if skipped := time.Duration(after-before) * time.Second; skipped > 0 {
				gaps++
				middle := Fields(change).Add(-skipped / 2)
				if got, err := Exact(middle, loc); !errors.Is(err, ErrSkipped) {
					t.Errorf("%s: skipped time %v: got %v, %v", name, middle, got, err)
				}
				if got := Forward(middle, loc); !got.Equal(change) {
					t.Errorf("%s: forward from %v: got %v, want %v", name, middle, got, change)
				}
			}
			// the start of the day is on that date, and nothing earlier is
			day := Fields(change).Truncate(24 * time.Hour)
			if got, err := StartOfDay(day, loc); err != nil || got.Format(time.DateOnly) != day.Format(time.DateOnly) || got.Add(-time.Second).Format(time.DateOnly) == day.Format(time.DateOnly) {
				t.Errorf("%s: start of %s: got %v, %v", name, day.Format(time.DateOnly), got, err)
			}
			at = change
		}
		if gaps == 0 {
			t.Errorf("%s: no skipped times checked", name)
		}
	}
}
