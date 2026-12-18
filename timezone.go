package DateTimeMate

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode"
)

// ZoneAliasesEnvVar names the environment variable holding pipe-delimited
// abbreviation overrides, e.g. DTMATE_TZ_ALIASES="IST=Asia/Jerusalem|CST=Asia/Shanghai".
// The library never reads it; the CLI parses it with ParseZoneAliases and
// passes the map to every operation that parses date/times
const ZoneAliasesEnvVar = "DTMATE_TZ_ALIASES"

var (
	ErrInvalidTimezone = errors.New("invalid timezone specification")
	ErrEmptyInput      = errors.New("empty input provided")
	ErrPre1970         = errors.New("date/times before 1970 are not converted by default because time zone data is unreliable before then")
)

// TimeZoneConverter converts date/times between time zones; ZoneAbbrevs
// supplies fixed UTC offsets for abbreviations such as EST or JST. Source
// fields fall back to built-in definitions for missing keys; targets retain
// IANA/numeric fallback only. Aliases maps abbreviations to IANA zone names
// and takes precedence over every other resolution, and
// AllowPre1970 permits conversions of date/times before 1970
type TimeZoneConverter struct {
	ZoneAbbrevs  map[string]ZoneDefinition
	Aliases      map[string]string
	AllowPre1970 bool
}

type OptionsTimeZoneConverter func(*TimeZoneConverter)

// NewTimeZoneConverter creates a new timezone converter with the given configuration
func NewTimeZoneConverter(options ...OptionsTimeZoneConverter) *TimeZoneConverter {
	tzc := new(TimeZoneConverter)
	for _, opt := range options {
		opt(tzc)
	}
	return tzc
}

func TimeZoneConverterWithZoneAbbrevs(zoneAbbrevs map[string]ZoneDefinition) OptionsTimeZoneConverter {
	return func(tzc *TimeZoneConverter) {
		tzc.ZoneAbbrevs = zoneAbbrevs
	}
}

func TimeZoneConverterWithAliases(aliases map[string]string) OptionsTimeZoneConverter {
	return func(tzc *TimeZoneConverter) {
		tzc.Aliases = aliases
	}
}

func TimeZoneConverterWithAllowPre1970(allow bool) OptionsTimeZoneConverter {
	return func(tzc *TimeZoneConverter) {
		tzc.AllowPre1970 = allow
	}
}

// ParseZoneAliases parses pipe-delimited abbreviation overrides such as
// "IST=Asia/Jerusalem|CST=Asia/Shanghai"; keys are uppercased and every
// value must name a valid IANA time zone
func ParseZoneAliases(spec string) (map[string]string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	aliases := make(map[string]string)
	for _, pair := range strings.Split(spec, "|") {
		if strings.TrimSpace(pair) == "" {
			continue
		}
		abbrev, zone, found := strings.Cut(pair, "=")
		abbrev = strings.TrimSpace(abbrev)
		zone = strings.TrimSpace(zone)
		if !found || abbrev == "" || zone == "" {
			return nil, fmt.Errorf("invalid alias %q: expected ABBREVIATION=IANA-zone", pair)
		}
		if _, err := loadIANALocation(zone); err != nil {
			return nil, fmt.Errorf("invalid alias %q: %q is not an IANA time zone", pair, zone)
		}
		key := strings.ToUpper(abbrev)
		if existing, ok := aliases[key]; ok {
			return nil, fmt.Errorf("duplicate alias %q: %s and %s", key, existing, zone)
		}
		aliases[key] = zone
	}
	return aliases, nil
}

// ConvertTimeZone converts a supported date/time to the target time zone.
// Source abbreviation fields use aliases, custom definitions, then built-in
// fixed definitions. Trailing IANA names and numeric zones are also supported;
// zone-less input is interpreted locally. After checking the returned error,
// callers may use Warnings to collect ambiguity diagnostics without printing.
func (c *TimeZoneConverter) ConvertTimeZone(sourceTime string, targetZone string) (time.Time, error) {
	results, err := c.ConvertTimeZones(sourceTime, targetZone)
	if err != nil {
		return time.Time{}, err
	}
	return results[0], nil
}

// ConvertTimeZones converts one date/time to each target time zone, following
// the same rules as ConvertTimeZone. The source is parsed once, so every
// result is the same instant even for a source such as "now". Results are in
// the order of the targets. Any invalid target fails the whole call with nil
// results. At least one target is required. After checking the returned error,
// callers may use WarningsForZones to collect diagnostics without printing.
func (c *TimeZoneConverter) ConvertTimeZones(sourceTime string, targetZones ...string) ([]time.Time, error) {
	parsed, targets, err := c.prepareConversion(sourceTime, targetZones, false)
	if err != nil {
		return nil, err
	}
	results := make([]time.Time, len(targets))
	for i, target := range targets {
		results[i] = parsed.time.In(target.location)
	}
	return results, nil
}

// checkConversionInput rejects an empty source, a missing target list, and
// empty targets, giving the position of an empty target among several.
func checkConversionInput(sourceTime string, targetZones []string) error {
	if strings.TrimSpace(sourceTime) == "" {
		return ErrEmptyInput
	}
	if len(targetZones) == 0 {
		return fmt.Errorf("%w: no target time zones specified", ErrEmptyInput)
	}
	for i, zone := range targetZones {
		if strings.TrimSpace(zone) != "" {
			continue
		}
		if len(targetZones) > 1 {
			return fmt.Errorf("target time zone %d: %w", i+1, ErrEmptyInput)
		}
		return ErrEmptyInput
	}
	return nil
}

// prepareConversion is the shared validation path for conversion and quiet
// warnings, including empty input, pre-1970 restrictions, and target policy.
func (c *TimeZoneConverter) prepareConversion(sourceTime string, targetZones []string, quiet bool) (parsedDateTime, []zoneResolution, error) {
	if err := checkConversionInput(sourceTime, targetZones); err != nil {
		return parsedDateTime{}, nil, err
	}
	sourceTime = strings.TrimSpace(sourceTime)
	parsed, err := c.parseSourceTimeDetailed(sourceTime, quiet)
	if err != nil {
		return parsedDateTime{}, nil, fmt.Errorf("failed to parse source time: %w", err)
	}
	if parsed.time.Year() < 1970 && !c.AllowPre1970 {
		return parsedDateTime{}, nil, fmt.Errorf("%w: %s", ErrPre1970, sourceTime)
	}
	targets := make([]zoneResolution, len(targetZones))
	for i, zone := range targetZones {
		zone = strings.TrimSpace(zone)
		targets[i], err = c.resolveTargetZone(zone)
		if err != nil {
			return parsedDateTime{}, nil, fmt.Errorf("failed to resolve target timezone %q: %w", zone, err)
		}
	}
	return parsed, targets, nil
}

// Warnings returns distinct ambiguity warnings for a successful conversion,
// target first, followed by explicit source fields in input order. It uses the
// actual selected definitions and suppresses only aliases actually applied.
// It is quiet and returns nil when conversion would fail; callers must check
// ConvertTimeZone's error before collecting warnings.
func (c *TimeZoneConverter) Warnings(sourceTime, targetZone string) []string {
	return c.WarningsForZones(sourceTime, targetZone)
}

// WarningsForZones is Warnings for a successful ConvertTimeZones call: targets
// in order, then source fields. With more than one target it also warns about
// a date/time that names no zone and so was read as local time, because an
// unquoted "12:00 UTC" makes UTC a target instead of the source's zone.
// Relative words and Unix timestamps do not trigger that warning. Like
// Warnings, it is quiet and returns nil when conversion would fail.
func (c *TimeZoneConverter) WarningsForZones(sourceTime string, targetZones ...string) []string {
	parsed, targets, err := c.prepareConversion(sourceTime, targetZones, true)
	if err != nil {
		return nil
	}
	var warnings []string
	for i, target := range targets {
		warnings = appendDistinctWarning(warnings, ambiguityWarning(strings.TrimSpace(targetZones[i]), target.definition))
	}
	if len(targets) > 1 {
		warnings = appendDistinctWarning(warnings, zonelessWarning(strings.TrimSpace(sourceTime), parsed))
	}
	return appendSourceWarnings(warnings, parsed.zones)
}

// ListIANAZones returns the IANA time zone names (e.g. America/New_York)
// that resolve against the time zone database in use, sorted; names from
// the generated ianaZoneNames list that no longer resolve are dropped
func ListIANAZones() []string {
	zones := make([]string, 0, len(ianaZoneNames))
	for _, name := range ianaZoneNames {
		if _, err := time.LoadLocation(name); err == nil {
			zones = append(zones, name)
		}
	}
	return zones
}

// FormatUTCOffset renders an offset in seconds east of UTC as ±HH:MM
func FormatUTCOffset(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign = "-"
		seconds = -seconds
	}
	return fmt.Sprintf("%s%02d:%02d", sign, seconds/3600, (seconds%3600)/60)
}

// resolveSourceAbbreviation applies converter policy at every source field:
// alias, custom definition, then the built-in fixed definition. It never
// mutates either map and intentionally differs from target resolution.
func (c *TimeZoneConverter) resolveSourceAbbreviation(token string) (zoneResolution, error) {
	if resolved, ok, err := lookupAlias(c.Aliases, token); ok {
		return resolved, err
	}
	key := strings.ToUpper(token)
	if def, ok := c.ZoneAbbrevs[key]; ok {
		return zoneResolution{location: time.FixedZone(key, def.Offset), definition: def}, nil
	}
	return resolveBuiltInAbbreviation(token)
}

// lookupAlias resolves token (case-insensitively) through an abbreviation to
// IANA zone map; ok reports whether the map has an entry for token, and an
// entry that does not name an IANA zone is an error rather than a fallthrough
func lookupAlias(aliases map[string]string, token string) (resolved zoneResolution, ok bool, err error) {
	key := strings.ToUpper(token)
	target, ok := aliases[key]
	if !ok {
		return zoneResolution{}, false, nil
	}
	loc, err := loadIANALocation(target)
	if err != nil {
		return zoneResolution{}, true, fmt.Errorf("%w: alias %s=%s does not name an IANA time zone", ErrInvalidTimezone, key, target)
	}
	return zoneResolution{location: loc, alias: target}, true, nil
}

// sourceSuffix resolves an explicit trailing zone, preserving IANA and numeric
// support while applying the same abbreviation policy as complete layouts.
func (c *TimeZoneConverter) sourceSuffix(token string) (sourceZone, *time.Location, error) {
	zone := sourceZone{token: token}
	if seconds, shaped, err := parseUTCOffset(token); shaped {
		zone.kind, zone.offset = sourceNumeric, seconds
		return zone, utcOffsetZone(seconds), err
	}
	if !isZoneName(token) {
		return zone, nil, nil
	}
	key := strings.ToUpper(token)
	_, alias := c.Aliases[key]
	_, custom := c.ZoneAbbrevs[key]
	_, builtin := LoadZoneDefinitions()[key]
	if alias || custom || builtin {
		resolved, err := c.resolveSourceAbbreviation(token)
		zone.kind, zone.definition, zone.alias = sourceAbbreviation, resolved.definition, resolved.alias
		return zone, resolved.location, err
	}
	if loc, err := loadIANALocation(token); err == nil {
		zone.kind = sourceIANA
		return zone, loc, nil
	}
	return zone, nil, nil
}

// parseSourceTime keeps the original internal convenience signature.
func (c *TimeZoneConverter) parseSourceTime(input string) (time.Time, error) {
	parsed, err := c.parseSourceTimeDetailed(input, false)
	return parsed.time, err
}

// parseSourceTimeDetailed first accepts complete zoned layouts, including RFC
// forms whose wall-clock prefix is not a supported layout. A matched layout's
// validation failure is final. Other trailing zones interpret a zone-less
// prefix in that location or reconcile its explicit fields at their instant.
func (c *TimeZoneConverter) parseSourceTimeDetailed(input string, quiet bool) (parsedDateTime, error) {
	input = strings.TrimSpace(input)
	options := parseOptions{resolve: c.resolveSourceAbbreviation, quiet: quiet}
	var suffix sourceZone
	var suffixLoc *time.Location
	idx := strings.LastIndex(input, " ")
	if idx != -1 {
		var err error
		suffix, suffixLoc, err = c.sourceSuffix(input[idx+1:])
		if err != nil {
			return parsedDateTime{}, err
		}
	}
	// A trailing IANA identifier is not an abbreviation field, even when its
	// spelling (e.g. Japan) is alphabetic. Explicit dictionary entries win.
	if suffixLoc == nil || suffix.kind != sourceIANA {
		if parsed, matched, err := parseCompleteZoned(input, options); matched {
			return parsed, err
		}
	}
	if suffixLoc != nil {
		wall := strings.TrimSpace(input[:idx])
		if ConvertRelativeDateToActual(wall) != wall {
			return parsedDateTime{}, fmt.Errorf("relative date/times cannot carry a time zone: %q", input)
		}
		if isPureInteger(wall) && isUnixTimestamp(wall) {
			return parsedDateTime{}, fmt.Errorf("a unix timestamp cannot carry a time zone: %q", input)
		}
		parsed, err := parseDateTimeOrUnixDetailed(wall, suffixLoc, options)
		if err != nil {
			return parsedDateTime{}, err
		}
		if len(parsed.zones) > 0 {
			parsed.time, err = reconcileZones(parsed.time, suffix.token, suffixLoc)
			if err != nil {
				return parsedDateTime{}, err
			}
		}
		_, suffix.offset = parsed.time.Zone()
		parsed.zones = append(parsed.zones, suffix)
		return parsed, nil
	}
	return parseDateTimeOrUnixDetailed(input, time.Local, options)
}

// reconcileZones handles a wall clock that carried its own zone or offset
// in addition to the trailing zone token: when both denote the same UTC
// offset at that instant the parsed instant is kept, otherwise the source
// is contradictory and rejected
func reconcileZones(t time.Time, zone string, loc *time.Location) (time.Time, error) {
	_, wallOffset := t.Zone()
	_, locOffset := t.In(loc).Zone()
	if wallOffset != locOffset {
		return time.Time{}, fmt.Errorf("source names both UTC%s and %s (UTC%s)", FormatUTCOffset(wallOffset), zone, FormatUTCOffset(locOffset))
	}
	return t.In(loc), nil
}

// parseUTCOffset parses a UTC offset written as ±HH, ±HHMM, or ±HH:MM
// (e.g. "+08", the abbreviation form many IANA zones print, or "-05:00"),
// optionally prefixed with a case-insensitive "UTC", which also permits a
// single-digit hour ("UTC+1" or "UTC+5:30"); the result is in seconds east
// of UTC. It is used for trailing source fields, for targets, and for
// interpreting numeric tokens in abbreviation layout fields. shaped reports
// whether the field is offset-shaped at all: a "UTC±" prefix, or a sign followed
// by 1-4 digits or by a colon-bearing field. A shaped but malformed or
// out-of-range field errors rather than falling through to parsers that
// would silently drop or misread it; longer signed digit runs (e.g.
// "-34200") are not shaped and are left to the seconds parser. "GMT±" is
// deliberately unsupported: IANA's Etc/GMT+1 means UTC-1, so the sign
// would be a trap
func parseUTCOffset(token string) (seconds int, shaped bool, err error) {
	body, prefixed := token, false
	if len(token) > 3 && strings.EqualFold(token[:3], "UTC") && (token[3] == '+' || token[3] == '-') {
		body, prefixed = token[3:], true
	}
	if body == "" || (body[0] != '+' && body[0] != '-') {
		return 0, false, nil
	}
	digits := body[1:]
	if !prefixed && !strings.Contains(digits, ":") && !(isAllDigits(digits) && len(digits) <= 4) {
		return 0, false, nil
	}
	hours, minutes, ok := offsetFields(digits, prefixed)
	if !ok {
		return 0, true, fmt.Errorf("invalid UTC offset %q: expected ±HH, ±HHMM, ±HH:MM, or UTC±H[:MM]", token)
	}
	if minutes > 59 {
		return 0, true, fmt.Errorf("invalid UTC offset %q: minutes must be 00-59", token)
	}
	seconds = hours*3600 + minutes*60
	if body[0] == '-' {
		seconds = -seconds
	}
	if seconds < -43200 || seconds > 50400 {
		return 0, true, fmt.Errorf("offset %q out of valid range (-12:00 to +14:00)", token)
	}
	return seconds, true, nil
}

// offsetFields splits the unsigned part of a UTC offset into hours and
// minutes; the accepted shapes are HH, HHMM, and HH:MM, plus H and H:MM
// when oneDigitHour is set (the "UTC±H" and "UTC±H:MM" forms)
func offsetFields(digits string, oneDigitHour bool) (hours, minutes int, ok bool) {
	var hh, mm string
	switch {
	case len(digits) == 1 && oneDigitHour && isAllDigits(digits):
		hh = digits
	case len(digits) == 2 && isAllDigits(digits):
		hh = digits
	case len(digits) == 4 && isAllDigits(digits):
		hh, mm = digits[:2], digits[2:]
	case len(digits) == 5 && digits[2] == ':' && isAllDigits(digits[:2]) && isAllDigits(digits[3:]):
		hh, mm = digits[:2], digits[3:]
	case len(digits) == 4 && oneDigitHour && digits[1] == ':' && isAllDigits(digits[:1]) && isAllDigits(digits[2:]):
		hh, mm = digits[:1], digits[2:]
	default:
		return 0, 0, false
	}
	hours, _ = strconv.Atoi(hh)
	if mm != "" {
		minutes, _ = strconv.Atoi(mm)
	}
	return hours, minutes, true
}

// utcOffsetZone returns a fixed zone for an offset in seconds east of UTC,
// named in the UTC±HH:MM form the tz CLI prints and accepts back
func utcOffsetZone(seconds int) *time.Location {
	return time.FixedZone("UTC"+FormatUTCOffset(seconds), seconds)
}

// isZoneName reports whether a field can name a time zone: an IANA path
// such as America/New_York, an alphabetic abbreviation such as EST, or a
// letters-and-digits IANA name such as EST5EDT; pure-numeric and signed
// fields (e.g. "-0500") are left to the offset and date/time parsers
func isZoneName(s string) bool {
	if strings.Contains(s, "/") {
		return true
	}
	hasLetter := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsDigit(r):
		default:
			return false
		}
	}
	return hasLetter
}

// resolveLocation resolves a time zone given as an aliased abbreviation,
// an abbreviation from ZoneAbbrevs (a fixed offset), an IANA name
// (DST aware, case-insensitive), a UTC offset such as "+05:30" or "UTC+1"
// (see parseUTCOffset), or a UTC offset in seconds; abbreviations
// are checked before IANA names because CET, EET, and WET are also IANA
// legacy zones with DST rules, which would silently turn "08:30 CET" on a
// summer date into 08:30 CEST; every other colliding name (EST, MST, HST,
// GMT, UTC) is a fixed IANA zone with the same offset as the table entry
func (c *TimeZoneConverter) resolveLocation(zone string) (*time.Location, error) {
	resolved, err := c.resolveTargetZone(zone)
	return resolved.location, err
}

// resolveTargetZone retains target policy while recording the chosen fixed
// definition or alias. Successful IANA/numeric fallback has no definition.
func (c *TimeZoneConverter) resolveTargetZone(zone string) (zoneResolution, error) {
	if resolved, ok, err := lookupAlias(c.Aliases, zone); ok {
		return resolved, err
	}
	upper := strings.ToUpper(zone)
	if def, ok := c.ZoneAbbrevs[upper]; ok {
		return zoneResolution{location: time.FixedZone(upper, def.Offset), definition: def}, nil
	}
	if loc, err := loadIANALocation(zone); err == nil {
		return zoneResolution{location: loc}, nil
	}
	if seconds, shaped, err := parseUTCOffset(zone); shaped {
		if err != nil {
			return zoneResolution{}, fmt.Errorf("%w: %v", ErrInvalidTimezone, err)
		}
		return zoneResolution{location: utcOffsetZone(seconds)}, nil
	}
	offset, err := parseOffset(zone)
	if err == nil {
		return zoneResolution{location: utcOffsetZone(offset)}, nil
	}
	if len(zone) > 0 && (zone[0] == '+' || zone[0] == '-' || (zone[0] >= '0' && zone[0] <= '9')) {
		return zoneResolution{}, fmt.Errorf("%w: %v", ErrInvalidTimezone, err)
	}
	return zoneResolution{}, ErrInvalidTimezone
}

// ianaZoneFold maps each generated IANA zone name, lowercased, to its
// canonical spelling so lookups are case-insensitive on every platform:
// filesystem lookups happen to be case-insensitive on macOS but not on
// Linux or in the embedded time/tzdata fallback
var ianaZoneFold = buildIANAZoneFold()

// buildIANAZoneFold builds the lowercased-to-canonical zone name map from
// the generated ianaZoneNames list
func buildIANAZoneFold() map[string]string {
	fold := make(map[string]string, len(ianaZoneNames))
	for _, name := range ianaZoneNames {
		fold[strings.ToLower(name)] = name
	}
	return fold
}

// loadIANALocation loads an IANA time zone by name, case-insensitively:
// the name is canonicalized against the generated zone list first, and
// names not on the list fall back to a direct lookup
func loadIANALocation(name string) (*time.Location, error) {
	if canonical, ok := ianaZoneFold[strings.ToLower(name)]; ok {
		name = canonical
	}
	return time.LoadLocation(name)
}

// parseOffset parses a UTC offset given in seconds (e.g. "19800" or
// "-34200") and validates it falls within -12:00 to +14:00; sign-prefixed
// values of 1-4 digits never reach it because parseUTCOffset claims them
// as ±HH or ±HHMM
func parseOffset(offset string) (int, error) {
	seconds, err := strconv.Atoi(strings.TrimPrefix(offset, "+"))
	if err != nil {
		return 0, fmt.Errorf("invalid offset %q: %w", offset, err)
	}
	if seconds < -43200 || seconds > 50400 {
		return 0, fmt.Errorf("offset %q out of valid range (-12:00 to +14:00)", offset)
	}
	return seconds, nil
}
