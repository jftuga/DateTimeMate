package DateTimeMate

import (
	"fmt"
	"strings"
	"time"

	"github.com/jftuga/DateTimeMate/internal/dtparse"
	"github.com/jftuga/DateTimeMate/internal/wallclock"
)

type sourceZoneKind int

const (
	sourceAbbreviation sourceZoneKind = iota
	sourceNumeric
	sourceIANA
)

// sourceZone records an explicit input field and the policy actually selected.
// A definition is copied, never retained as a pointer into a caller-owned map.
// alias is nonempty only when that field used a configured IANA alias.
type sourceZone struct {
	kind       sourceZoneKind
	token      string
	offset     int
	definition ZoneDefinition
	alias      string
}

// parsedDateTime retains field order and explicit-zone provenance for later
// diagnostics and reconciliation. An empty zones slice means zone-less input.
type parsedDateTime struct {
	time  time.Time
	zones []sourceZone
	shape sourceShape
}

// sourceShape records which parts of a date/time the source spelled out.
type sourceShape int

const (
	shapeDateTime sourceShape = iota
	shapeDateOnly
	shapeTimeOnly
)

// dateOnlyIf returns shapeDateOnly when dateOnly is true, else shapeDateTime.
func dateOnlyIf(dateOnly bool) sourceShape {
	if dateOnly {
		return shapeDateOnly
	}
	return shapeDateTime
}

type zoneResolution struct {
	location   *time.Location
	definition ZoneDefinition
	alias      string
}

type abbreviationResolver func(string) (zoneResolution, error)

// parseOptions selects the source abbreviation policy and permits quiet
// diagnostic parsing without changing process globals or suppressing errors.
type parseOptions struct {
	resolve abbreviationResolver
	quiet   bool
}

// resolveBuiltInAbbreviation never consults time.Local or process aliases.
func resolveBuiltInAbbreviation(token string) (zoneResolution, error) {
	key := strings.ToUpper(token)
	if def, ok := LoadZoneDefinitions()[key]; ok {
		return zoneResolution{location: time.FixedZone(key, def.Offset), definition: def}, nil
	}
	return zoneResolution{}, fmt.Errorf("zone abbreviation %q is not resolvable in this input position", token)
}

// zoneAliases is the source policy of shared parsing (Reformat, Diff, Dur):
// a caller-supplied alias to an IANA zone, then the built-in fixed definition.
// A nil map is exactly the built-in policy.
type zoneAliases map[string]string

// resolve applies the alias first and never mutates the map.
func (aliases zoneAliases) resolve(token string) (zoneResolution, error) {
	if resolved, ok, err := lookupAlias(aliases, token); ok {
		return resolved, err
	}
	return resolveBuiltInAbbreviation(token)
}

// sharedParseOptions selects the shared-parsing source policy for aliases.
func sharedParseOptions(aliases map[string]string, quiet bool) parseOptions {
	return parseOptions{resolve: zoneAliases(aliases).resolve, quiet: quiet}
}

// resolveParsedZones resolves neutral wall-clock components only after all
// literal fields have been retained. Numeric fields establish an instant;
// abbreviations/aliases must agree at that instant, including UTC at zero.
func resolveParsedZones(raw dtparse.Result, options parseOptions) (parsedDateTime, error) {
	resolver := options.resolve
	if resolver == nil {
		resolver = resolveBuiltInAbbreviation
	}
	var zones []sourceZone
	var locations []*time.Location
	numericIndex := -1
	for _, field := range raw.Fields {
		zone := sourceZone{token: field.Token}
		var loc *time.Location
		if field.Numeric {
			zone.kind, zone.offset = sourceNumeric, field.Offset
			loc = time.FixedZone("", field.Offset)
			if field.Offset == 0 {
				loc = time.UTC
			}
			if field.Layout == "MST" {
				offset, _, err := parseUTCOffset(field.Token)
				if err != nil {
					return parsedDateTime{}, err
				}
				zone.offset = offset
				loc = time.FixedZone(field.Token, offset)
			}
		} else {
			resolution, err := resolver(field.Token)
			if err != nil {
				return parsedDateTime{}, err
			}
			zone.kind, zone.definition, zone.alias = sourceAbbreviation, resolution.definition, resolution.alias
			loc = resolution.location
		}
		if zone.kind == sourceNumeric && numericIndex < 0 {
			numericIndex = len(zones)
		}
		zones = append(zones, zone)
		locations = append(locations, loc)
	}
	if len(zones) == 0 {
		return parsedDateTime{}, fmt.Errorf("zoned layout has no zone fields")
	}
	first := 0
	if numericIndex >= 0 {
		first = numericIndex
	}
	// an abbreviation aliased to an IANA zone can name a skipped time
	parsed, err := wallclock.Exact(raw.Time, locations[first])
	if err != nil {
		return parsedDateTime{}, err
	}
	// Numeric fields take precedence only in establishing the instant, never in
	// overriding a contradictory definition. The last agreeing field supplies
	// the display location, preserving canonical abbreviation output.
	for i := range zones {
		reconciled, err := reconcileZones(parsed, zones[i].token, locations[i])
		if err != nil {
			return parsedDateTime{}, err
		}
		parsed = reconciled
		_, zones[i].offset = parsed.Zone()
	}
	return parsedDateTime{time: parsed, zones: zones}, nil
}

// parseStrictZoned tries the common zoned layouts using neutral parsing and
// returns matched for terminal validation failures as well as successes.
func parseStrictZoned(source string, options parseOptions) (parsedDateTime, bool, error) {
	for _, layout := range zonedLayouts {
		raw, matched, err := dtparse.ParseZonedLayout(layout, source)
		if matched {
			if err != nil {
				return parsedDateTime{}, true, err
			}
			parsed, err := resolveParsedZones(raw, options)
			return parsed, true, err
		}
		if outOfRangeParseError(err) {
			return parsedDateTime{}, true, fmt.Errorf("invalid date/time %q: %v", source, err)
		}
	}
	return parsedDateTime{}, false, nil
}

// parseCompleteZoned also considers fallback zoned layouts before a converter
// splits a suffix. A failed matched layout never falls through to that split.
func parseCompleteZoned(source string, options parseOptions) (parsedDateTime, bool, error) {
	if parsed, matched, err := parseStrictZoned(source, options); matched {
		return parsed, true, err
	}
	raw, matched, err := dtparse.ParseZoned(source)
	if !matched || err != nil {
		return parsedDateTime{}, matched, err
	}
	parsed, err := resolveParsedZones(raw, options)
	return parsed, true, err
}

// parseDateTimeDetailed is the shared four-layer parser. Only zone-less input
// uses loc; strict and fallback zoned layouts use the same provenance resolver.
func parseDateTimeDetailed(source string, loc *time.Location, options parseOptions) (parsedDateTime, error) {
	for _, layout := range wallClockLayouts {
		t, err := dtparse.ParseWallClock(layout, source, loc)
		if err == nil {
			return parsedDateTime{time: t, shape: dateOnlyIf(layout == time.DateOnly)}, nil
		}
		if outOfRangeParseError(err) {
			return parsedDateTime{}, fmt.Errorf("invalid date/time %q: %v", source, err)
		}
	}
	if parsed, matched, err := parseStrictZoned(source, options); matched {
		return parsed, err
	}
	if t, claimed, err := parseSlashDate(source, loc, options.quiet); claimed {
		return parsedDateTime{time: t, shape: dateOnlyIf(!strings.ContainsAny(source, " T"))}, err
	}
	raw, err := dtparse.ParseDetailed(source, loc)
	if err != nil {
		return parsedDateTime{}, err
	}
	if raw.Kind == dtparse.KindZoned {
		return resolveParsedZones(raw, options)
	}
	if raw.Kind == dtparse.KindTimeOnly {
		return parsedDateTime{time: raw.Time, shape: shapeTimeOnly}, nil
	}
	return parsedDateTime{time: raw.Time, shape: dateOnlyIf(!raw.HasClock)}, nil
}

// parseDateTimeOrUnixDetailed shares normalization, integer and relative-date
// handling with every library operation and retains metadata for diagnostics.
func parseDateTimeOrUnixDetailed(source string, loc *time.Location, options parseOptions) (parsedDateTime, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return parsedDateTime{}, ErrEmptyInput
	}
	if isPureInteger(source) {
		if strings.HasPrefix(source, "-") {
			return parsedDateTime{}, fmt.Errorf("timestamps can't be negative: %v", source)
		}
		var t time.Time
		var err error
		if isUnixTimestamp(source) {
			t, err = unixStringToTime(source)
		} else {
			t, err = parseIntegerDateTime(source, loc)
		}
		digits := timestampDigits(source)
		return parsedDateTime{time: t, shape: dateOnlyIf(digits == 4 || digits == 8)}, err
	}
	return parseDateTimeDetailed(ConvertRelativeDateToActual(source), loc, options)
}
