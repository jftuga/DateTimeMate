// stats.go implements summary statistics for a list of date/times. By
// default only the time of day of each source is used, which answers "what
// time of day does this usually happen?" and handles times on both sides of
// midnight. With Dates set, each source is a point in time, which answers
// "when did these things happen?".

package DateTimeMate

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jftuga/DateTimeMate/internal/humandur"
	"github.com/jftuga/DateTimeMate/internal/offsetstats"
)

// spreadLimit is the standard deviation above which a mean time of day says
// little about the sources. Times spread evenly around the clock approach
// about 6h56m, and equal numbers of 09:00 and 17:00 give about 4h.
const spreadLimit = 3*time.Hour + 30*time.Minute

// clockPeriod is one full turn of a 24-hour clock.
const clockPeriod = 24 * time.Hour

const (
	statsClockLayout = "15:04:05"
	statsDatesLayout = "2006-01-02 15:04:05 -0700 MST"
)

// ErrNoTimeOfDay is returned when a source is only a date and Dates is not
// set. Reading it as the start of the day would give a misleading result.
var ErrNoTimeOfDay = errors.New("has no time of day")

// ErrNoDate is returned when a source is only a time of day and Dates is set.
// Reading it as today would give a misleading result.
var ErrNoDate = errors.New("has no date")

// Stats summarizes Sources, a list of date/times in any format that Reformat
// accepts. By default the dates are ignored and the time of day is used as
// written in each source's own zone; Unix timestamps and relative dates use
// the local time of day. Dates uses the full date/time instead. Brief
// shortens the durations in the formatted output, such as "18m15s". Aliases
// maps abbreviations to IANA zone names (see StatsWithAliases).
type Stats struct {
	Sources []string
	Dates   bool
	Brief   bool
	Aliases map[string]string
}

// OptionsStats is a functional option used to configure a Stats.
type OptionsStats func(*Stats)

// StatsResult holds the statistics calculated by CalculateStats.
//
// Without Dates, Earliest, Latest, Mean and Median carry the placeholder date
// 0000-01-01 UTC, as time.Parse gives a bare time, and only their time of day
// is meaningful. Earliest and Latest then follow the times across midnight,
// so for 23:50 and 00:10 Latest is 00:10, which is Before Earliest.
//
// With Dates, Mean and Median are in the zone of the earliest source.
type StatsResult struct {
	Count    int
	Earliest time.Time
	Latest   time.Time
	Range    time.Duration
	Mean     time.Time
	Median   time.Time
	// StdDev is the sample standard deviation (dividing by Count-1); it is
	// zero when Count is 1
	StdDev time.Duration
	// Spread reports that the times of day are too spread out around the
	// clock for Mean to be useful; it is always false with Dates
	Spread bool
}

// StatsSourceError reports which source CalculateStats could not use. Index
// is the zero-based position in Sources.
type StatsSourceError struct {
	Index int
	Err   error
}

// Error names the source by its one-based position.
func (e *StatsSourceError) Error() string {
	return fmt.Sprintf("value %d: %v", e.Index+1, e.Err)
}

// Unwrap returns the underlying error.
func (e *StatsSourceError) Unwrap() error {
	return e.Err
}

// NewStats returns a Stats configured with the given options.
func NewStats(options ...OptionsStats) *Stats {
	stats := &Stats{}
	for _, opt := range options {
		opt(stats)
	}
	return stats
}

// StatsWithSources sets the date/times to summarize, in any order.
func StatsWithSources(sources ...string) OptionsStats {
	return func(opt *Stats) {
		opt.Sources = sources
	}
}

// StatsWithDates includes the date of each source instead of using only its
// time of day.
func StatsWithDates(dates bool) OptionsStats {
	return func(opt *Stats) {
		opt.Dates = dates
	}
}

// StatsWithBrief enables brief durations in the formatted output, such as
// "18m15s".
func StatsWithBrief(brief bool) OptionsStats {
	return func(opt *Stats) {
		opt.Brief = brief
	}
}

// StatsWithAliases resolves the abbreviations in Sources through aliases
// (abbreviation to IANA zone, as returned by ParseZoneAliases) before the
// built-in fixed definitions; an aliased abbreviation follows that zone's DST
// rules.
func StatsWithAliases(aliases map[string]string) OptionsStats {
	return func(opt *Stats) {
		opt.Aliases = aliases
	}
}

// String returns a human-readable summary of the Stats configuration.
func (stats *Stats) String() string {
	return fmt.Sprintf("Sources:%v Dates:%v Brief:%v", stats.Sources, stats.Dates, stats.Brief)
}

// CalculateStats returns the statistics of Sources, both as formatted lines
// such as "mean:     23:58:44" and as a StatsResult. The formatted lines
// omit the standard deviation when there is only one source.
//
// A source that cannot be parsed, has no time of day, or (with Dates) has no
// date fails with a *StatsSourceError.
func (stats *Stats) CalculateStats() ([]string, StatsResult, error) {
	if len(stats.Sources) == 0 {
		return nil, StatsResult{}, errors.New("no date/times to summarize")
	}
	times, err := stats.parseSources()
	if err != nil {
		return nil, StatsResult{}, err
	}
	var result StatsResult
	if stats.Dates {
		result, err = summarizeInstants(times)
		if err != nil {
			return nil, StatsResult{}, err
		}
	} else {
		result = summarizeTimesOfDay(times)
	}
	return stats.formatResult(result), result, nil
}

// parseSources parses every source, requiring each to spell out the parts
// that the selected mode uses.
//
// Without Dates, zone-less sources are read in UTC: their date is irrelevant,
// so a time that the local clock skips on that date is still a valid time of
// day. The slash-date order is irrelevant too, so its warning is suppressed.
func (stats *Stats) parseSources() ([]time.Time, error) {
	loc := time.UTC
	if stats.Dates {
		loc = time.Local
	}
	options := sharedParseOptions(stats.Aliases, !stats.Dates)
	times := make([]time.Time, len(stats.Sources))
	for i, source := range stats.Sources {
		parsed, err := parseDateTimeOrUnixDetailed(source, loc, options)
		if err != nil {
			return nil, &StatsSourceError{Index: i, Err: err}
		}
		if stats.Dates && parsed.shape == shapeTimeOnly {
			return nil, &StatsSourceError{Index: i, Err: fmt.Errorf("%q %w", source, ErrNoDate)}
		}
		if !stats.Dates && parsed.shape == shapeDateOnly {
			return nil, &StatsSourceError{Index: i, Err: fmt.Errorf("%q %w", source, ErrNoTimeOfDay)}
		}
		times[i] = parsed.time
		if isAmbiguousSlashDate(source) {
			// the parser has already warned if a warning is due, and the
			// same order applies to every source, so once is enough
			options.quiet = true
		}
	}
	return times, nil
}

// isAmbiguousSlashDate reports whether source starts with a slash-separated
// date that reads as a valid month and day in either order.
func isAmbiguousSlashDate(source string) bool {
	first, second, _, ok := slashDateFields(strings.TrimSpace(source))
	return ok && first <= 12 && second <= 12
}

// timeOfDay returns the time elapsed on t's own clock face since 00:00.
func timeOfDay(t time.Time) time.Duration {
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second + time.Duration(t.Nanosecond())
}

// atTimeOfDay is the inverse of timeOfDay, on the placeholder date that
// time.Parse gives a bare time; offsets of a day or more wrap around.
func atTimeOfDay(offset int64) time.Time {
	return time.Date(0, time.January, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(offset) % clockPeriod)
}

// summarizeTimesOfDay summarizes the clock times of a non-empty list. The
// clock is cut where the times vary least, so that times on both sides of
// midnight form one continuous range.
func summarizeTimesOfDay(times []time.Time) StatsResult {
	offsets := make([]int64, len(times))
	for i, t := range times {
		offsets[i] = int64(timeOfDay(t))
	}
	slices.Sort(offsets)
	summary := offsetstats.Summarize(offsetstats.Unroll(offsets, int64(clockPeriod)))
	stdDev := time.Duration(math.Round(summary.StdDev))
	return StatsResult{
		Count:    len(times),
		Earliest: atTimeOfDay(summary.Min),
		Latest:   atTimeOfDay(summary.Max),
		Range:    time.Duration(summary.Max - summary.Min),
		Mean:     atTimeOfDay(summary.Mean),
		Median:   atTimeOfDay(summary.Median),
		StdDev:   stdDev,
		Spread:   stdDev > spreadLimit,
	}
}

// summarizeInstants summarizes a non-empty list of points in time, measuring
// elapsed time as Diff does. It sorts times in place.
func summarizeInstants(times []time.Time) (StatsResult, error) {
	slices.SortStableFunc(times, time.Time.Compare)
	earliest, latest := times[0], times[len(times)-1]
	// Sub silently clamps a difference that overflows time.Duration, so
	// check the round trip; every other offset is no larger than this one
	if !earliest.Add(latest.Sub(earliest)).Equal(latest) {
		return StatsResult{}, errors.New("the date/times span more than the representable range of about 292 years")
	}
	offsets := make([]int64, len(times))
	for i, t := range times {
		offsets[i] = int64(t.Sub(earliest))
	}
	summary := offsetstats.Summarize(offsets)
	return StatsResult{
		Count:    len(times),
		Earliest: earliest,
		Latest:   latest,
		Range:    time.Duration(summary.Max),
		Mean:     earliest.Add(time.Duration(summary.Mean)),
		Median:   earliest.Add(time.Duration(summary.Median)),
		StdDev:   time.Duration(math.Round(summary.StdDev)),
	}, nil
}

// formatResult renders one aligned "label: value" line per statistic.
func (stats *Stats) formatResult(result StatsResult) []string {
	layout := statsClockLayout
	if stats.Dates {
		layout = statsDatesLayout
	}
	lines := []string{
		fmt.Sprintf("count:    %d", result.Count),
		"earliest: " + result.Earliest.Format(layout),
		"latest:   " + result.Latest.Format(layout),
		"range:    " + stats.formatLength(result.Range),
		"mean:     " + result.Mean.Format(layout),
		"median:   " + result.Median.Format(layout),
	}
	if result.Count > 1 {
		lines = append(lines, "stddev:   "+stats.formatLength(result.StdDev))
	}
	return lines
}

// formatLength renders a duration rounded to the nearest second, or to the
// nearest microsecond when it is shorter than one second.
func (stats *Stats) formatLength(length time.Duration) string {
	precision := time.Second
	if length < time.Second {
		precision = time.Microsecond
	}
	formatted := humandur.Format(length.Round(precision))
	if stats.Brief {
		formatted = shrinkPeriod(formatted)
	}
	return formatted
}
