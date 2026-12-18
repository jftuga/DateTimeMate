package DateTimeMate

import (
	"fmt"
	"github.com/jftuga/DateTimeMate/internal/datecalc"
	"github.com/jftuga/DateTimeMate/internal/wallclock"
	"github.com/lestrrat-go/strftime"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// internal operation selectors for addOrSub
const (
	opAdd = iota
	opSub
)

// Dur adds or subtracts a period from a date/time; Aliases maps
// abbreviations to IANA zone names (see DurWithAliases)
type Dur struct {
	From         string
	Period       string
	Repeat       int
	Until        string
	OutputFormat string
	Aliases      map[string]string
}

type OptionsDur func(*Dur)

const (
	// a period is a series of amount/unit pairs; the amount must start at the
	// beginning of the string or after whitespace so that a fractional amount
	// such as "1.5" can never be partially matched as "5"; long-form unit
	// names are case-insensitive, matching conv and durmath (brief units stay
	// case-sensitive because "D" means days while "m" means minutes)
	expanded string = `(?:^|\s)(\d+(?:\.\d+)?)\s((?i:years?|weeks?|days?|hours?|minutes?|seconds?|milliseconds?|microseconds?|nanoseconds?))`
	hintMsg  string = "Hint: duplicate durations not allowed; dates in uppercase; times in lowercase"

	// maxUntilIterations is a backstop against unbounded output from the
	// until and repeat options
	maxUntilIterations = 1_000_000
)

var expandedRegexp = regexp.MustCompile(expanded)

func NewDur(options ...OptionsDur) *Dur {
	dur := &Dur{}
	for _, opt := range options {
		opt(dur)
	}
	return dur
}

func DurWithFrom(from string) OptionsDur {
	return func(dur *Dur) {
		dur.From = from
	}
}

func DurWithDur(d string) OptionsDur {
	return func(dur *Dur) {
		dur.Period = d
	}
}

func DurWithRepeat(repeat int) OptionsDur {
	return func(dur *Dur) {
		dur.Repeat = repeat
	}
}
func DurWithUntil(until string) OptionsDur {
	return func(dur *Dur) {
		dur.Until = until
	}
}

func DurWithOutputFormat(outputFormat string) OptionsDur {
	return func(dur *Dur) {
		dur.OutputFormat = outputFormat
	}
}

// DurWithAliases resolves the abbreviations in From and Until through
// aliases (abbreviation to IANA zone, as returned by ParseZoneAliases) before
// the built-in fixed definitions; an aliased abbreviation follows that zone's
// DST rules
func DurWithAliases(aliases map[string]string) OptionsDur {
	return func(dur *Dur) {
		dur.Aliases = aliases
	}
}

func (dur *Dur) String() string {
	return fmt.Sprintf("From:%v Period:%v Repeat:%v Until:%v OutputFormat:%v", dur.From, dur.Period, dur.Repeat, dur.Until, dur.OutputFormat)
}

func (dur *Dur) Add() ([]string, error) {
	return dur.addOrSub(opAdd)
}

func (dur *Dur) Sub() ([]string, error) {
	return dur.addOrSub(opSub)
}

// addOrSub - calculates a date/time when given a starting date/time and a duration
// also handle: the repeat and until options, relative dates, Unix timestamps,
// output formatting
func (dur *Dur) addOrSub(op int) ([]string, error) {
	if dur.Repeat < 0 {
		return nil, fmt.Errorf("repeat must not be negative: %d", dur.Repeat)
	}
	if dur.Repeat > maxUntilIterations {
		return nil, fmt.Errorf("repeat must not exceed %d results: %d", maxUntilIterations, dur.Repeat)
	}
	if dur.Repeat > 0 && dur.Until != "" {
		return nil, fmt.Errorf("repeat & until are mutually exclusive")
	}

	from, err := parseDateTimeOrUnix(dur.From, dur.Aliases)
	if err != nil {
		return nil, err
	}
	periodMatches, err := parsePeriod(dur.Period)
	if err != nil {
		return nil, err
	}

	var all []time.Time
	steps := newStepper(from, periodMatches, op)
	switch {
	case dur.Until == "":
		for i := 0; i < max(dur.Repeat, 1); i++ {
			to, _, err := steps.next()
			if err != nil {
				return nil, err
			}
			all = append(all, to)
		}
	default: // until
		u, err := parseDateTimeOrUnix(dur.Until, dur.Aliases)
		if err != nil {
			return nil, err
		}
		// the until date/time must lie in the direction of travel, otherwise
		// the loop would exit immediately with an empty result and no error
		if opAdd == op && !u.After(from) {
			return nil, fmt.Errorf("until date/time %q is not after from %q", dur.Until, dur.From)
		}
		if opSub == op && !u.Before(from) {
			return nil, fmt.Errorf("until date/time %q is not before from %q", dur.Until, dur.From)
		}
		for i := 0; ; i++ {
			if i >= maxUntilIterations {
				return nil, fmt.Errorf("until would produce more than %d results", maxUntilIterations)
			}
			to, advanced, err := steps.next()
			if err != nil {
				return nil, err
			}
			if !advanced {
				return nil, fmt.Errorf("duration %q does not advance toward the until date/time", dur.Period)
			}
			if opAdd == op {
				if to.After(u) {
					break
				}
			} else {
				if to.Before(u) {
					break
				}
			}
			all = append(all, to)
		}
	}
	return dur.renderResults(all)
}

// renderResults converts computed date/times to strings, applying the
// optional strftime output format which also supports the unix time %s modifier
func (dur *Dur) renderResults(all []time.Time) ([]string, error) {
	rendered := make([]string, 0, len(all))
	if len(dur.OutputFormat) == 0 {
		for _, t := range all {
			rendered = append(rendered, t.String())
		}
		return rendered, nil
	}
	f, err := strftime.New(dur.OutputFormat, strftime.WithUnixSeconds('s'))
	if err != nil {
		return nil, err
	}
	for _, t := range all {
		rendered = append(rendered, f.FormatString(t))
	}
	return rendered, nil
}

// parsePeriod parses a period in either long or brief format into
// (amount, unit) pairs, erroring if any part of the period is not
// understood; error messages quote the caller's original input, never the
// internal brief-to-long expansion
func parsePeriod(period string) ([][2]string, error) {
	original := period
	indexes := expandedRegexp.FindAllStringSubmatchIndex(period, -1)
	if len(indexes) == 0 {
		// brief format is being used so first expand it to the long format
		var err error
		period, err = expandPeriod(period)
		if nil != err {
			return nil, err
		}
		indexes = expandedRegexp.FindAllStringSubmatchIndex(period, -1)
		if len(indexes) == 0 {
			return nil, fmt.Errorf("[parsePeriod] Invalid duration: %s", original)
		}
	}

	// every character must belong to a match, otherwise part of the
	// period, such as the "2m" in "1 hour 2m", would be silently ignored
	var matches [][2]string
	var leftover strings.Builder
	prev := 0
	for _, m := range indexes {
		leftover.WriteString(period[prev:m[0]])
		prev = m[1]
		matches = append(matches, [2]string{period[m[2]:m[3]], period[m[4]:m[5]]})
	}
	leftover.WriteString(period[prev:])
	if remains := strings.TrimSpace(leftover.String()); remains != "" {
		return nil, fmt.Errorf("[parsePeriod] Invalid duration %q in: %s. %s", remains, original, hintMsg)
	}
	return matches, nil
}

// stepper applies a period repeatedly. A period of whole calendar units is
// stepped on the calendar and each result is then found in the location, so
// that landing on a time skipped by a clock change does not move later results.
type stepper struct {
	at       time.Time
	location *time.Location
	period   [][2]string
	op       int
	calendar bool
}

// newStepper returns a stepper that starts at from.
func newStepper(from time.Time, period [][2]string, op int) *stepper {
	s := &stepper{at: from, location: from.Location(), period: period, op: op, calendar: isCalendarPeriod(period)}
	if s.calendar {
		s.at = wallclock.Fields(from)
	}
	return s
}

// next returns the following date/time and whether the period moved at all,
// which a zero-length period does not.
func (s *stepper) next() (to time.Time, advanced bool, err error) {
	to, err = applyPeriod(s.at, s.period, s.op)
	if err != nil {
		return time.Time{}, false, err
	}
	advanced = !to.Equal(s.at)
	s.at = to
	if s.calendar {
		to = wallclock.Forward(to, s.location)
	}
	return to, advanced, nil
}

// isCalendarPeriod reports whether a parsed period has only whole amounts of
// calendar units; a fractional amount is applied as elapsed time.
func isCalendarPeriod(period [][2]string) bool {
	for _, match := range period {
		amount, err := strconv.ParseFloat(match[0], 64)
		if err != nil || amount != math.Trunc(amount) || !datecalc.IsCalendarUnit(normalizeUnit(match[1])) {
			return false
		}
	}
	return true
}

// applyPeriod applies each (amount, unit) pair of a parsed period to a date/time
// when op==opAdd, then add; when op==opSub, then subtract
// the integer part of an amount uses datecalc's calendar-aware functions; any
// fractional part is applied as nanoseconds
func applyPeriod(to time.Time, periodMatches [][2]string, op int) (time.Time, error) {
	sign := +1
	if op == opSub {
		sign = -1
	}
	for _, match := range periodMatches {
		amount, word := match[0], normalizeUnit(match[1])
		value, err := strconv.ParseFloat(amount, 64)
		if err != nil {
			return to, err
		}
		if value > math.MaxInt32 {
			return to, fmt.Errorf("amount too large: %s", amount)
		}
		whole, frac := math.Modf(value)
		to, err = datecalc.Apply(to, word, int(whole), sign)
		if err != nil {
			return to, err
		}
		if frac > 0 {
			// the fractional part of an amount is applied as nanoseconds
			// (unitNanos in conv.go defines a year as 365.25 days), so the
			// calendar-aware datecalc functions still handle the integer part
			ns := time.Duration(math.Round(frac * float64(unitNanos[word])))
			to = to.Add(time.Duration(sign) * ns)
		}
	}
	return to, nil
}

// expandPeriod convert a brief style period into a long period
// only allow one replacement per each period
// Ex: 1h2m3s => 1 hour 2 minutes 3 seconds
func expandPeriod(period string) (string, error) {
	// the intermediate placeholders are control characters, which cannot
	// appear in legitimate input; reject them up front so they can never
	// be smuggled in as unit names
	for _, ch := range period {
		if ch < 0x20 && ch != '\t' {
			return "", fmt.Errorf("[expandPeriod] Invalid period: %s. %s", period, hintMsg)
		}
	}

	// a direct string replace will not work because some
	// periods have overlapping strings, such as 's' with 'ms, 'us', 'ns'
	// therefore convert each period to a unique string first
	s := period
	s = strings.Replace(s, "ns", "\x01", 1)
	s = strings.Replace(s, "us", "\x02", 1)
	s = strings.Replace(s, "µs", "\x02", 1)
	s = strings.Replace(s, "ms", "\x03", 1)
	s = strings.Replace(s, "s", "\x04", 1)
	s = strings.Replace(s, "m", "\x05", 1)
	s = strings.Replace(s, "h", "\x06", 1)
	s = strings.Replace(s, "D", "\x07", 1)
	s = strings.Replace(s, "W", "\x08", 1)
	// Month (M) not supported
	s = strings.Replace(s, "Y", "\x0b", 1)

	// now convert from the unique string back to the corresponding duration
	p := s
	p = strings.Replace(p, "\x01", " nanoseconds ", 1)
	p = strings.Replace(p, "\x02", " microseconds ", 1)
	p = strings.Replace(p, "\x03", " milliseconds ", 1)
	p = strings.Replace(p, "\x04", " seconds ", 1)
	p = strings.Replace(p, "\x05", " minutes ", 1)
	p = strings.Replace(p, "\x06", " hours ", 1)
	p = strings.Replace(p, "\x07", " days ", 1)
	p = strings.Replace(p, "\x08", " weeks ", 1)
	// Month (M) not supported
	p = strings.Replace(p, "\x0b", " years ", 1)

	// ensure each time & period was successfully replaced
	// len of Fields should always be even because is part
	// of the period is a two element tuple of
	// a numeric amount and a duration
	words := strings.Fields(p)
	if len(words)%2 == 1 {
		return "", fmt.Errorf("[expandPeriod] Invalid period: %s. %s", period, hintMsg)
	}

	// check that every other element is a number; quote the caller's
	// original period in the error, never the internal expansion, whose
	// placeholder replacements mangle unrecognized text ("1 month" used to
	// error with `parsing "ont"`)
	for i := 0; i < len(words); i += 2 {
		_, err := strconv.ParseFloat(words[i], 64)
		if err != nil {
			return "", fmt.Errorf("[expandPeriod] Invalid period: %s. %s", period, hintMsg)
		}
	}
	return p, nil
}
