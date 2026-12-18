package DateTimeMate

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jftuga/DateTimeMate/internal/dtparse"
	"github.com/jftuga/DateTimeMate/internal/wallclock"
	"github.com/lestrrat-go/strftime"
)

// ReadmeMd is the project README, embedded here (next to the file at the
// module root) because go:embed cannot reference parent directories from
// the cmd package; the CLI extracts its -e examples from it.
//
//go:embed README.md
var ReadmeMd string

const (
	ModName    string = "DateTimeMate"
	ModVersion string = "1.26.0"
	ModUrl     string = "https://github.com/jftuga/DateTimeMate"
)

// DateOrderEnvVar names the environment variable that controls how an
// ambiguous slash-separated date such as "01/02/2024" is interpreted:
// "MDY" (month/day/year, the default) or "DMY" (day/month/year).
// Unambiguous dates such as "25/12/2024" parse the same way regardless of
// this variable. When an ambiguous date is parsed and the variable is not
// set, a warning naming the variable is written to stderr.
const DateOrderEnvVar = "DTMATE_DATE_ORDER"

// this type of data structure is needed to preserve order as
// replacement always needs to be performed in this order
// otherwise you may get results such as:
// 1h12m1s123millis456us788ns (millis instead of ms)
// 123micros (micros instead of us)
var abbrevMap = [][]string{
	{"nanoseconds", "ns"},
	{"microseconds", "us"},
	{"milliseconds", "ms"},
	{"seconds", "s"},
	{"minutes", "m"},
	{"hours", "h"},
	{"days", "D"},
	{"weeks", "W"},
	{"years", "Y"},
	{"nanosecond", "ns"},
	{"microsecond", "us"},
	{"millisecond", "ms"},
	{"second", "s"},
	{"minute", "m"},
	{"hour", "h"},
	{"day", "D"},
	{"week", "W"},
	{"year", "Y"},
}

// ConvertRelativeDateToActual converts "yesterday", "today", "tomorrow"
// into actual dates; yesterday and tomorrow are -/+ 24 hours of current time
func ConvertRelativeDateToActual(from string) string {
	switch strings.ToLower(from) {
	case "now", "today":
		return time.Now().Format("2006-01-02 15:04:05")
	case "yesterday":
		// Add keeps the documented "exactly 24 hours" promise; AddDate
		// is calendar-day arithmetic, which is 23 or 25 real hours on the
		// two DST transition days
		return time.Now().Add(-24 * time.Hour).Format("2006-01-02 15:04:05")
	case "tomorrow":
		return time.Now().Add(24 * time.Hour).Format("2006-01-02 15:04:05")
	}
	return from
}

// shrinkPeriod convert a period into a brief period
// only allow one replacement per each period
// Ex: 1 hour 2 minutes 3 seconds => 1h2m3s
func shrinkPeriod(period string) string {
	for _, tuple := range abbrevMap {
		period = strings.Replace(period, tuple[0], tuple[1], 1)
	}

	return strings.ReplaceAll(period, " ", "")
}

// removeTrailingS convert plural to singular, such as "hours" to "hour"
func removeTrailingS(s string) string {
	return strings.TrimSuffix(s, "s")
}

// wallClockLayouts are the most common zone-less layouts, interpreted in
// the local time zone and tried before every other layer; the 14-digit
// compact layout is included so it parses deterministically as a date/time
// rather than reaching a layer that could misread the digit run
var wallClockLayouts = []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02", "20060102150405"}

// zonedLayouts carry their own zone or offset, which must be preserved in
// the result (e.g. reformatting "...Z" with %Z must print UTC, not local)
var zonedLayouts = []string{time.RFC3339Nano, "2006-01-02 15:04:05 -0700 MST", "2006-01-02 15:04:05 -0700", "2006-01-02 15:04:05 MST", time.UnixDate, time.RFC1123Z, time.RFC1123, time.RubyDate}

// isAllDigits reports whether s is non-empty and contains only ASCII digits
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// slashDateFields splits the leading token of source into the two 1-2 digit
// fields and the 2 or 4 digit year of a slash-separated date such as
// "01/02/2024", "1/2/24", or "1/2/2024 08:30"; ok is false when the token
// does not have that shape; two-digit years must be claimed here, otherwise
// they fall through to parsers that ignore DateOrderEnvVar and can even
// replace the year with the current one ("12/31/24" used to parse as
// December 31 of the current year)
func slashDateFields(source string) (first, second, yearDigits int, ok bool) {
	token := source
	if i := strings.IndexAny(token, " T"); i != -1 {
		token = token[:i]
	}
	parts := strings.Split(token, "/")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	if len(parts[0]) > 2 || len(parts[1]) > 2 || (len(parts[2]) != 4 && len(parts[2]) != 2) {
		return 0, 0, 0, false
	}
	for _, part := range parts {
		if !isAllDigits(part) {
			return 0, 0, 0, false
		}
	}
	first, _ = strconv.Atoi(parts[0])
	second, _ = strconv.Atoi(parts[1])
	return first, second, len(parts[2]), true
}

// slashDateTimeSuffixes are the time-of-day layouts accepted after a
// slash-separated date; the empty suffix accepts a bare date, the space and
// "T" separated forms both accept times with and without seconds, and am/pm
// is accepted both joined to the time and separated by a space
var slashDateTimeSuffixes = []string{"", " 15:04:05", "T15:04:05", " 15:04", "T15:04", " 3:04:05PM", " 3:04PM", " 3:04:05pm", " 3:04pm", " 3:04:05 PM", " 3:04 PM", " 3:04:05 pm", " 3:04 pm"}

// parseSlashDate parses slash-separated dates, whose field order the layered
// parsers disagree on: month first (the default) or day first when
// DateOrderEnvVar is set to "DMY". A field greater than 12 disambiguates on
// its own, regardless of the variable; an ambiguous date parsed with the
// variable unset triggers a stderr warning naming it unless quiet is true.
// The claimed return
// reports whether the input has the slash-date shape at all; when true the
// caller must not try other parsers, so that no shape can silently fall
// through to a parser with a different field order.
func parseSlashDate(source string, loc *time.Location, quiet bool) (time.Time, bool, error) {
	first, second, yearDigits, ok := slashDateFields(source)
	if !ok {
		return time.Time{}, false, nil
	}
	var monthFirst bool
	switch {
	case first > 12 && second > 12:
		return time.Time{}, true, fmt.Errorf("invalid date %q: neither %d nor %d can be a month", source, first, second)
	case first > 12:
		monthFirst = false
	case second > 12:
		monthFirst = true
	default:
		order := strings.ToUpper(strings.TrimSpace(os.Getenv(DateOrderEnvVar)))
		switch order {
		case "", "MDY":
			if order == "" && !quiet {
				fmt.Fprintf(os.Stderr, "warning: %q is ambiguous: interpreting as month/day/year; set %s=DMY to override\n", source, DateOrderEnvVar)
			}
			monthFirst = true
		case "DMY":
			monthFirst = false
		default:
			return time.Time{}, true, fmt.Errorf("%s must be MDY or DMY, not %q", DateOrderEnvVar, order)
		}
	}
	yearLayout := "2006"
	if yearDigits == 2 {
		yearLayout = "06"
	}
	dateLayout := "1/2/" + yearLayout
	if !monthFirst {
		dateLayout = "2/1/" + yearLayout
	}
	for _, suffix := range slashDateTimeSuffixes {
		t, err := dtparse.ParseWallClock(dateLayout+suffix, source, loc)
		if err == nil {
			return t, true, nil
		}
		if outOfRangeParseError(err) {
			return time.Time{}, true, fmt.Errorf("invalid date/time %q: %v", source, err)
		}
	}
	return time.Time{}, true, fmt.Errorf("unable to parse date/time: %q", source)
}

// outOfRangeParseError reports whether a parse error means the input
// matched the layout's shape but a component value was invalid (e.g.
// "2024-02-30": day out of range) or a clock change skips the time; such
// input must be rejected immediately rather than falling through to lenient
// parsers that silently normalize or even mangle it ("08:61:00" used to come
// back as "08:06:01")
func outOfRangeParseError(err error) bool {
	return err != nil && (errors.Is(err, wallclock.ErrSkipped) || strings.Contains(err.Error(), "out of range"))
}

// parseDateTime parses a date/time string, interpreting zone-less input in
// the local time zone and explicit abbreviations through the fixed table.
func parseDateTime(source string) (time.Time, error) {
	return parseDateTimeIn(source, time.Local)
}

// parseDateTimeIn supplies the location for zone-less input, including the
// date stamped onto a bare time; explicit zone fields use their own policy.
func parseDateTimeIn(source string, loc *time.Location) (time.Time, error) {
	parsed, err := parseDateTimeDetailed(source, loc, parseOptions{})
	return parsed.time, err
}

// Reformat converts a date/time string into a specified format. The source can be:
//   - A Unix timestamp (e.g., "1700265600")
//   - A relative date (e.g., "yesterday", "now")
//   - Any other parseable date format
//
// The outputFormat parameter uses strftime format specifiers, with additional
// support for Unix seconds via '%s'.
//
// Example usage:
//
//	s, err := Reformat("1700265600", "%Y-%m-%d")         // Unix timestamp to date
//	s, err := Reformat("yesterday", "%Y-%m-%d %H:%M:%S") // Relative date to datetime
//	s, err := Reformat("2024-01-01", "%s")               // Date to Unix timestamp
//
// Returns an error if:
//   - The outputFormat is invalid
//   - The source date cannot be parsed
//   - The time parser initialization fails
func Reformat(source string, outputFormat string) (string, error) {
	return ReformatWithAliases(source, outputFormat, nil)
}

// ReformatWithAliases is Reformat with abbreviation overrides: each key of
// aliases (an uppercase abbreviation such as "EST") maps to an IANA zone name
// and takes precedence over the built-in fixed definition. Input tokens match
// keys case-insensitively. An aliased abbreviation follows that zone's DST
// rules. Build the map with ParseZoneAliases, which uppercases keys and
// validates zones; a nil map behaves exactly like Reformat.
func ReformatWithAliases(source string, outputFormat string, aliases map[string]string) (string, error) {
	t, err := parseDateTimeOrUnix(strings.TrimSpace(source), aliases)
	if err != nil {
		return "", err
	}
	return FormatTime(t, outputFormat)
}

// FormatTime renders an already-parsed time.Time using strftime format
// specifiers, with additional support for Unix seconds via '%s'. Unlike
// Reformat it performs no parsing, so the time's location (and therefore
// %Z, %z and %s) is preserved exactly.
//
// Returns an error if the outputFormat is invalid.
func FormatTime(t time.Time, outputFormat string) (string, error) {
	// creates a new Strftime instance
	// outputFormat is a pattern string that follows strftime formatting
	// the additional formatting behavior allows this to also use the unix time %s modifier
	f, err := strftime.New(outputFormat, strftime.WithUnixSeconds('s'))
	if err != nil {
		return "", err
	}
	return f.FormatString(t), nil
}

// timestampDigits returns the number of digits in a pure integer string,
// ignoring any leading sign
func timestampDigits(s string) int {
	s = strings.TrimPrefix(s, "+")
	s = strings.TrimPrefix(s, "-")
	return len(s)
}

// unixStringToTime converts a string containing a Unix timestamp to time.Time.
// It accepts timestamps in seconds (up to 10 digits) and milliseconds (13 digits).
// Returns the corresponding time.Time and any error encountered during conversion.
//
// If the input string is not a valid integer, is empty, is negative, or has an
// ambiguous digit count (11, 12, or more than 13 digits), it returns a zero
// time.Time and an error.
func unixStringToTime(timestamp string) (time.Time, error) {
	timestamp = strings.TrimSpace(timestamp)
	unixTime, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	if unixTime < 0 {
		return time.Time{}, fmt.Errorf("timestamps can't be negative: %v", timestamp)
	}

	switch digits := timestampDigits(timestamp); {
	case digits <= 10:
		return time.Unix(unixTime, 0), nil
	case digits == 13:
		return time.UnixMilli(unixTime), nil
	default:
		return time.Time{}, fmt.Errorf("ambiguous timestamp length %d for %q: expected up to 10 digits (seconds) or exactly 13 (milliseconds)", digits, timestamp)
	}
}

// isPureInteger reports whether a string contains a valid signed 64-bit
// base-10 integer, matching the range used by unixStringToTime on every platform.
func isPureInteger(s string) bool {
	_, err := strconv.ParseInt(s, 10, 64)
	return err == nil
}

// isUnixTimestamp reports whether a string should be treated as a Unix
// timestamp: a pure integer of 10 to 13 digits; 10 digits are seconds and
// 13 are milliseconds, while ambiguous 11 and 12 digit values are rejected
// with an error by unixStringToTime instead of falling through to the
// date/time parser; other digit counts are excluded so values such as
// "2024" or a 14-digit compact date/time like "20240101080102" are still
// parsed as date/times
func isUnixTimestamp(s string) bool {
	digits := timestampDigits(s)
	return isPureInteger(s) && digits >= 10 && digits <= 13
}

// parseIntegerDateTime parses a pure-integer date/time that is not a Unix
// timestamp: 4 digits are a year, 8 digits a compact date, and 14 digits a
// compact date/time, all interpreted in the given time zone; any other
// digit count errors rather than falling through to a parser that would
// misread the digits as a time of day on the current date
func parseIntegerDateTime(source string, loc *time.Location) (time.Time, error) {
	var layout string
	switch timestampDigits(source) {
	case 4:
		layout = "2006"
	case 8:
		layout = "20060102"
	case 14:
		layout = "20060102150405"
	default:
		return time.Time{}, fmt.Errorf("ambiguous integer date/time %q: expected 4 digits (year), 8 (date), 10 (seconds), 13 (milliseconds), or 14 (date/time)", source)
	}
	t, err := dtparse.ParseWallClock(layout, source, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("unable to parse integer date/time %q: %w", source, err)
	}
	return t, nil
}

// parseDateTimeOrUnix parses a date/time string, treating 10-digit (seconds)
// and 13-digit (milliseconds) integers as Unix timestamps; negative integers
// are rejected because timestamps can't be negative, other integers are
// parsed as compact date/times, and anything else is converted from a
// relative date and parsed as a date/time; empty input is rejected because
// the lenient fallback parsers silently read it as the current time; explicit
// abbreviations resolve through aliases first, then the built-in table
func parseDateTimeOrUnix(source string, aliases map[string]string) (time.Time, error) {
	parsed, err := parseDateTimeOrUnixDetailed(source, time.Local, sharedParseOptions(aliases, false))
	return parsed.time, err
}
