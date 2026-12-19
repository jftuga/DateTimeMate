// stats_test.go checks the Stats API: times of day on both sides of midnight,
// full date/times, which sources each mode accepts, and the formatted lines.
// The time-of-day cases come from the midnight-stats project, with expected
// values from an independent calculation.
package DateTimeMate

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// setLocalZone changes the local time zone for one test
func setLocalZone(t *testing.T, name string) {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = old })
}

// mustStats calculates statistics and fails the test on any error
func mustStats(t *testing.T, options ...OptionsStats) ([]string, StatsResult) {
	t.Helper()
	lines, result, err := NewStats(options...).CalculateStats()
	if err != nil {
		t.Fatal(err)
	}
	return lines, result
}

func TestStatsTimeOfDay(t *testing.T) {
	tests := []struct {
		name                           string
		sources                        string
		earliest, latest, mean, median string
		stdDev                         float64 // seconds, rounded
	}{
		{"one minute before midnight", "00:00 00:00 00:00 00:00 00:00 00:00 23:59", "23:59:00", "00:00:00", "23:59:51", "00:00:00", 23},
		{"many around midnight", "23:48 00:07 23:55 00:12 23:42 00:03 23:59 00:15 23:51 00:01 23:37 00:09 23:57 00:20 23:45", "23:37:00", "00:20:00", "23:58:44", "23:59:00", 756},
		{"even count", "23:50 23:59 00:00 00:10", "23:50:00", "00:10:00", "23:59:45", "23:59:30", 491},
		{"skewed before midnight", "23:15 23:50 00:10", "23:15:00", "00:10:00", "23:45:00", "23:50:00", 1670},
		{"around noon", "11:59 12:00", "11:59:00", "12:00:00", "11:59:30", "11:59:30", 42},
		{"lunch", "11:40 11:55 12:05 12:30", "11:40:00", "12:30:00", "12:02:30", "12:00:00", 1261},
		{"after midnight", "00:05 00:10 00:15", "00:05:00", "00:15:00", "00:10:00", "00:10:00", 300},
		{"before midnight", "23:50 23:55 23:59", "23:50:00", "23:59:00", "23:54:40", "23:55:00", 271},
		{"single", "23:59", "23:59:00", "23:59:00", "23:59:00", "23:59:00", 0},
		{"wide", "22:00 02:00 01:00 23:00", "22:00:00", "02:00:00", "00:00:00", "00:00:00", 6573},
		{"identical", "08:30 08:30 08:30", "08:30:00", "08:30:00", "08:30:00", "08:30:00", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sources := strings.Fields(tt.sources)
			_, result := mustStats(t, StatsWithSources(sources...))
			got := []string{result.Earliest.Format(time.TimeOnly), result.Latest.Format(time.TimeOnly), result.Mean.Format(time.TimeOnly), result.Median.Format(time.TimeOnly)}
			want := []string{tt.earliest, tt.latest, tt.mean, tt.median}
			if !slices.Equal(got, want) {
				t.Errorf("earliest, latest, mean, median = %v, want %v", got, want)
			}
			if seconds := math.Round(result.StdDev.Seconds()); seconds != tt.stdDev {
				t.Errorf("StdDev = %v seconds, want %v", seconds, tt.stdDev)
			}
			if result.Count != len(sources) || result.Spread {
				t.Errorf("Count = %d, Spread = %v", result.Count, result.Spread)
			}
			for _, position := range []time.Time{result.Earliest, result.Latest, result.Mean, result.Median} {
				if position.IsZero() || position.Format("2006-01-02 MST") != "0000-01-01 UTC" {
					t.Errorf("%v does not have the placeholder date of a bare time", position)
				}
			}

			slices.Reverse(sources)
			if _, reversed := mustStats(t, StatsWithSources(sources...)); reversed != result {
				t.Errorf("reversed input gave %+v, want %+v", reversed, result)
			}
		})
	}
}

// the time of day is the one written in the source, whatever its zone
func TestStatsTimeOfDayAsWritten(t *testing.T) {
	setLocalZone(t, "Asia/Tokyo")
	_, result := mustStats(t, StatsWithSources("2026-12-14 09:00:00 -0500", "2026-12-15T09:10:00+01:00", "2026-07-01 09:20", "9:30 AM"))
	if got := result.Mean.Format(time.TimeOnly); got != "09:15:00" {
		t.Errorf("mean = %s, want 09:15:00", got)
	}
}

// an epoch timestamp has no written time of day, so the local zone applies
func TestStatsTimeOfDayEpoch(t *testing.T) {
	for zone, want := range map[string]string{"America/New_York": "09:00:00", "UTC": "14:00:00"} {
		t.Run(zone, func(t *testing.T) {
			setLocalZone(t, zone)
			_, result := mustStats(t, StatsWithSources("1765720800", "1765720800000"))
			if got := result.Mean.Format(time.TimeOnly); got != want {
				t.Errorf("mean = %s, want %s", got, want)
			}
		})
	}
}

// a time that the local clock skips on some date is still a time of day
func TestStatsTimeOfDaySkippedLocally(t *testing.T) {
	setLocalZone(t, "America/New_York")
	_, result := mustStats(t, StatsWithSources("2024-03-10 02:30", "02:30"))
	if got := result.Mean.Format(time.TimeOnly); got != "02:30:00" {
		t.Errorf("mean = %s, want 02:30:00", got)
	}
	if _, _, err := NewStats(StatsWithSources("2024-03-10 02:30"), StatsWithDates(true)).CalculateStats(); err == nil {
		t.Error("a skipped date/time was accepted with Dates")
	}
}

func TestStatsSpread(t *testing.T) {
	tests := []struct {
		sources string
		want    bool
	}{
		{"00:00 06:00 12:00 18:00", true},
		{"09:00 09:05 17:00 17:05", true},
		{"09:00 11:00 13:00 15:00 17:00", false},
		{"12:00", false},
	}
	for _, tt := range tests {
		if _, result := mustStats(t, StatsWithSources(strings.Fields(tt.sources)...)); result.Spread != tt.want {
			t.Errorf("%s: Spread = %v (StdDev %v), want %v", tt.sources, result.Spread, result.StdDev, tt.want)
		}
	}
	if _, result := mustStats(t, StatsWithSources("2024-01-01", "2026-01-01"), StatsWithDates(true)); result.Spread {
		t.Error("Spread is set with Dates")
	}
}

func TestStatsDates(t *testing.T) {
	setLocalZone(t, "America/New_York")
	tests := []struct {
		name    string
		sources []string
		want    []string
	}{
		{
			name:    "bedtimes out of order",
			sources: []string{"2026-12-16 23:40", "2026-12-14 23:50", "2026-12-18 00:20", "2026-12-16 00:10"},
			want: []string{
				"count:    4",
				"earliest: 2026-12-14 23:50:00 -0500 EST",
				"latest:   2026-12-18 00:20:00 -0500 EST",
				"range:    3 days 30 minutes",
				"mean:     2026-12-16 12:00:00 -0500 EST",
				"median:   2026-12-16 11:55:00 -0500 EST",
				"stddev:   1 day 7 hours 6 minutes 51 seconds",
			},
		},
		{
			name:    "elapsed time across a clock change",
			sources: []string{"2024-03-01", "2024-03-31"},
			want: []string{
				"count:    2",
				"earliest: 2024-03-01 00:00:00 -0500 EST",
				"latest:   2024-03-31 00:00:00 -0400 EDT",
				"range:    4 weeks 1 day 23 hours",
				"mean:     2024-03-16 00:30:00 -0400 EDT",
				"median:   2024-03-16 00:30:00 -0400 EDT",
				"stddev:   3 weeks 4 hours 24 minutes 35 seconds",
			},
		},
		{
			name:    "mixed zones use the zone of the earliest",
			sources: []string{"2026-12-14T15:00:00Z", "2026-12-14T09:00:00+01:00"},
			want: []string{
				"count:    2",
				"earliest: 2026-12-14 09:00:00 +0100 +0100",
				"latest:   2026-12-14 15:00:00 +0000 UTC",
				"range:    7 hours",
				"mean:     2026-12-14 12:30:00 +0100 +0100",
				"median:   2026-12-14 12:30:00 +0100 +0100",
				"stddev:   4 hours 56 minutes 59 seconds",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if lines, _ := mustStats(t, StatsWithSources(tt.sources...), StatsWithDates(true)); !slices.Equal(lines, tt.want) {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestStatsAliases(t *testing.T) {
	aliases, err := ParseZoneAliases("CST=Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	_, result := mustStats(t, StatsWithSources("2026-12-02 08:00:00 CST", "2026-12-02 00:00:00 UTC"), StatsWithDates(true), StatsWithAliases(aliases))
	if result.Range != 0 {
		t.Errorf("Range = %v, want 0", result.Range)
	}
}

func TestStatsFormat(t *testing.T) {
	tests := []struct {
		name    string
		sources string
		brief   bool
		want    []string
	}{
		{name: "long", sources: "23:50 00:10 23:40 00:20", want: []string{"count:    4", "earliest: 23:40:00", "latest:   00:20:00", "range:    40 minutes", "mean:     00:00:00", "median:   00:00:00", "stddev:   18 minutes 15 seconds"}},
		{name: "brief", sources: "23:50 00:10 23:40 00:20", brief: true, want: []string{"count:    4", "earliest: 23:40:00", "latest:   00:20:00", "range:    40m", "mean:     00:00:00", "median:   00:00:00", "stddev:   18m15s"}},
		{name: "single has no deviation", sources: "8:00", want: []string{"count:    1", "earliest: 08:00:00", "latest:   08:00:00", "range:    0 seconds", "mean:     08:00:00", "median:   08:00:00"}},
		{name: "under one second", sources: "08:00:00 08:00:00.25", want: []string{"count:    2", "earliest: 08:00:00", "latest:   08:00:00", "range:    250 milliseconds", "mean:     08:00:00", "median:   08:00:00", "stddev:   176 milliseconds 777 microseconds"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if lines, _ := mustStats(t, StatsWithSources(strings.Fields(tt.sources)...), StatsWithBrief(tt.brief)); !slices.Equal(lines, tt.want) {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestStatsSourceErrors(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		dates   bool
		is      error // nil when only the message matters
		message string
	}{
		{name: "dashed date", source: "2024-01-01", is: ErrNoTimeOfDay, message: `value 2: "2024-01-01" has no time of day`},
		{name: "slash date", source: "12/14/2026", is: ErrNoTimeOfDay, message: "has no time of day"},
		{name: "month name", source: "Jan 2, 2024", is: ErrNoTimeOfDay, message: "has no time of day"},
		{name: "year", source: "2024", is: ErrNoTimeOfDay, message: "has no time of day"},
		{name: "compact date", source: "20240101", is: ErrNoTimeOfDay, message: "has no time of day"},
		{name: "bare time", source: "23:50", dates: true, is: ErrNoDate, message: `value 2: "23:50" has no date`},
		{name: "bare am/pm time", source: "3:04 PM", dates: true, is: ErrNoDate, message: "has no date"},
		{name: "empty", source: " ", is: ErrEmptyInput, message: "value 2: "},
		{name: "unparseable", source: "foo", message: `value 2: unable to parse date/time: "foo"`},
		{name: "out of range", source: "24:00", message: "out of range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, result, err := NewStats(StatsWithSources("2026-12-14 08:00", tt.source), StatsWithDates(tt.dates)).CalculateStats()
			var sourceErr *StatsSourceError
			if !errors.As(err, &sourceErr) || sourceErr.Index != 1 {
				t.Fatalf("err = %v, want a StatsSourceError for index 1", err)
			}
			if tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("err = %v, want it to wrap %v", err, tt.is)
			}
			if !strings.Contains(err.Error(), tt.message) {
				t.Errorf("err = %q, missing %q", err, tt.message)
			}
			if lines != nil || result != (StatsResult{}) {
				t.Errorf("failure returned %v, %+v", lines, result)
			}
		})
	}
}

func TestStatsOtherErrors(t *testing.T) {
	if _, _, err := NewStats().CalculateStats(); err == nil {
		t.Error("no sources: expected an error")
	}
	if _, _, err := NewStats(StatsWithSources("1600-01-01", "2026-01-01"), StatsWithDates(true)).CalculateStats(); err == nil || !strings.Contains(err.Error(), "292 years") {
		t.Errorf("range error = %v", err)
	}
	// an irrelevant date must still be a real one
	if _, _, err := NewStats(StatsWithSources("2024-02-30 08:00")).CalculateStats(); err == nil {
		t.Error("an impossible date was accepted")
	}
}

// the order of an ambiguous slash date matters only when dates are used
func TestStatsSlashDateWarning(t *testing.T) {
	t.Setenv(DateOrderEnvVar, "")
	for _, dates := range []bool{false, true} {
		want := 0
		if dates {
			want = 1 // once, not once per source
		}
		file, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stderr
		os.Stderr = file
		_, _, statsErr := NewStats(StatsWithSources("25/12/2024 08:00", "1/2/2024 08:00", "1/3/2024 08:00"), StatsWithDates(dates)).CalculateStats()
		os.Stderr = old
		file.Close()
		if statsErr != nil {
			t.Fatal(statsErr)
		}
		output, err := os.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Count(string(output), "is ambiguous"); got != want {
			t.Errorf("dates=%v: got %d warnings, want %d: %q", dates, got, want, output)
		}
	}
}

func TestStatsString(t *testing.T) {
	stats := NewStats(StatsWithSources("08:00", "09:00"), StatsWithBrief(true))
	if got, want := stats.String(), "Sources:[08:00 09:00] Dates:false Brief:true"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
