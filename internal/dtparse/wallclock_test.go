package dtparse

import (
	"errors"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jftuga/DateTimeMate/internal/wallclock"
)

func loadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestParseWallClockSkipped(t *testing.T) {
	const clock, date = "2006-01-02 15:04:05", "2006-01-02"
	tests := []struct {
		name, zone, layout, source string
		want                       string // empty when ErrSkipped is expected
	}{
		{name: "before the change", zone: "America/New_York", layout: clock, source: "2024-03-10 01:59:59", want: "2024-03-10T01:59:59-05:00"},
		{name: "first skipped second", zone: "America/New_York", layout: clock, source: "2024-03-10 02:00:00"},
		{name: "last skipped second", zone: "America/New_York", layout: clock, source: "2024-03-10 02:59:59"},
		{name: "after the change", zone: "America/New_York", layout: clock, source: "2024-03-10 03:00:00", want: "2024-03-10T03:00:00-04:00"},
		{name: "12-hour layout", zone: "America/New_York", layout: "Jan 2, 2006 3:4 PM", source: "Mar 10, 2024 2:30 AM"},
		{name: "repeated time is valid", zone: "America/New_York", layout: clock, source: "2024-11-03 01:30:00", want: "2024-11-03T01:30:00-04:00"},
		{name: "half-hour change", zone: "Australia/Lord_Howe", layout: clock, source: "2024-10-06 02:15:00"},
		{name: "after half-hour change", zone: "Australia/Lord_Howe", layout: clock, source: "2024-10-06 02:30:00", want: "2024-10-06T02:30:00+11:00"},
		{name: "explicit skipped midnight", zone: "America/Santiago", layout: clock, source: "2024-09-08 00:00:00"},
		{name: "date with skipped midnight, west", zone: "America/Santiago", layout: date, source: "2024-09-08", want: "2024-09-08T01:00:00-03:00"},
		{name: "date with skipped midnight, east", zone: "Africa/Cairo", layout: date, source: "2024-04-26", want: "2024-04-26T01:00:00+03:00"},
		{name: "date on an ordinary change day", zone: "America/New_York", layout: date, source: "2024-03-10", want: "2024-03-10T00:00:00-05:00"},
		{name: "date with two midnights, second chosen by time.Date", zone: "Asia/Gaza", layout: date, source: "2016-10-29", want: "2016-10-29T00:00:00+03:00"},
		{name: "date with two midnights, first chosen by time.Date", zone: "America/Havana", layout: date, source: "2024-11-03", want: "2024-11-03T00:00:00-04:00"},
		{name: "whole date skipped", zone: "Pacific/Apia", layout: date, source: "2011-12-30"},
		{name: "date after a skipped date", zone: "Pacific/Apia", layout: date, source: "2011-12-31", want: "2011-12-31T00:00:00+14:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseWallClock(tt.layout, tt.source, loadLocation(t, tt.zone))
			if tt.want == "" {
				if !errors.Is(err, wallclock.ErrSkipped) {
					t.Fatalf("got %v, %v; want ErrSkipped", got, err)
				}
				return
			}
			if err != nil || got.Format(time.RFC3339) != tt.want {
				t.Errorf("got %v, %v; want %s", got, err, tt.want)
			}
		})
	}
}

func TestParseTimeTodaySkipped(t *testing.T) {
	now := time.Date(2024, 3, 10, 12, 0, 0, 0, loadLocation(t, "America/New_York"))
	if got, err := parseTimeToday("15:4", "02:30", now); !errors.Is(err, wallclock.ErrSkipped) {
		t.Errorf("got %v, %v; want ErrSkipped", got, err)
	}
	if got, err := parseTimeToday("15:4", "03:30", now); err != nil || got.Format(time.RFC3339) != "2024-03-10T03:30:00-04:00" {
		t.Errorf("got %v, %v", got, err)
	}
}
