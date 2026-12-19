package dtparse

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ZoneField retains a literal field before time.Parse can interpret it in
// time.Local or special-case UTC. Numeric fields also retain their offset.
type ZoneField struct {
	Token   string
	Layout  string
	Numeric bool
	Offset  int
}

// Result carries layout provenance. For KindZoned, Time contains the original
// wall-clock components in UTC, not the resolved instant. The caller resolves
// Fields in order using its own abbreviation policy.
type Result struct {
	Time   time.Time
	Kind   Kind
	Fields []ZoneField
	// HasClock reports whether a KindWallClock layout read a time of day.
	HasClock bool
}

var fieldPositions = regexp.MustCompile(`\S+`)

// ParseZonedLayout parses one supported Go layout in a neutral location.
// Zone fields in this grammar are whitespace-delimited MST/numeric elements
// or an ISO numeric suffix. Replacing those elements before parsing preserves
// wall-clock components even for UTC next to a contradictory numeric offset.
// The layout itself remains the grammar: replacing fields does not bypass
// validation of dates, separators, weekdays, or fractional seconds.
// matched distinguishes a validated shape (including invalid zone values)
// from a layout mismatch, so callers cannot discard a failed zone validation.
func ParseZonedLayout(layout, source string) (result Result, matched bool, err error) {
	result.Kind = KindZoned
	layoutFields := strings.Fields(layout)
	positions := fieldPositions.FindAllStringIndex(source, -1)
	if len(layoutFields) != len(positions) {
		return result, false, fmt.Errorf("date/time %q does not match layout %q", source, layout)
	}
	type replacement struct {
		start, end           int
		value, numericLayout string
	}
	var replacements []replacement
	for i, field := range layoutFields {
		start, end := positions[i][0], positions[i][1]
		if field == "MST" {
			replacements = append(replacements, replacement{start, end, "MST", ""})
			continue
		}
		// These are all numeric zone elements used by the supported layouts.
		for _, element := range []string{"Z07:00", "-07:00", "-0700", "Z07", "-07"} {
			if !strings.HasSuffix(field, element) {
				continue
			}
			width := len(element)
			if element[0] == 'Z' && strings.HasSuffix(source[start:end], "Z") {
				width = 1
			}
			if end-start < width {
				return result, false, fmt.Errorf("missing offset in %q", source)
			}
			token := source[end-width : end]
			if token != "Z" && token[0] != '+' && token[0] != '-' {
				return result, false, fmt.Errorf("missing numeric zone in %q", source)
			}
			zero := strings.NewReplacer("7", "0", "Z", "+").Replace(element)
			replacements = append(replacements, replacement{end - width, end, zero, element})
			break
		}
	}
	neutral := source
	for i := len(replacements) - 1; i >= 0; i-- {
		r := replacements[i]
		neutral = neutral[:r.start] + r.value + neutral[r.end:]
	}
	parsed, err := time.ParseInLocation(layout, neutral, time.UTC)
	if err != nil {
		return result, false, err
	}
	result.Time = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), parsed.Nanosecond(), time.UTC)
	for _, r := range replacements {
		token := source[r.start:r.end]
		f := ZoneField{Token: token, Layout: r.numericLayout, Numeric: r.numericLayout != ""}
		numericLayout := r.numericLayout
		if !f.Numeric {
			f.Layout = "MST"
			if strings.HasPrefix(token, "+") || strings.HasPrefix(token, "-") {
				switch len(token) {
				case 3:
					numericLayout = "-07"
				case 5:
					numericLayout = "-0700"
				default:
					return Result{}, false, fmt.Errorf("invalid numeric zone name %q", token)
				}
				f.Numeric = true
			}
		}
		if f.Numeric {
			offsetTime, err := time.ParseInLocation(numericLayout, token, time.UTC)
			if err != nil {
				return Result{}, true, fmt.Errorf("invalid numeric zone %q: %w", token, err)
			}
			_, f.Offset = offsetTime.Zone()
		} else if !abbreviationToken(token) {
			return Result{}, false, fmt.Errorf("invalid zone field %q", token)
		}
		result.Fields = append(result.Fields, f)
	}
	return result, true, nil
}

// abbreviationToken accepts ASCII alphabetic dictionary keys in an MST
// field. Numeric zone names are handled separately with their own offsets.
func abbreviationToken(token string) bool {
	if len(token) < 2 {
		return false
	}
	for _, c := range token {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
			return false
		}
	}
	return true
}
