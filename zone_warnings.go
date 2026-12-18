package DateTimeMate

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// ZoneAmbiguityWarnings returns distinct warnings for explicit ambiguous zone
// abbreviations, in input field order, using the same grammar and built-in
// definitions as Reformat, Diff, and Dur without aliases. It returns nil for
// invalid input or when no warning applies, and never prints diagnostics.
// Check the operation's error first: an empty warning list is not a validity
// check.
func ZoneAmbiguityWarnings(source string) []string {
	return ZoneAmbiguityWarningsWithAliases(source, nil)
}

// ZoneAmbiguityWarningsWithAliases is ZoneAmbiguityWarnings for an operation
// that was given the same aliases (ReformatWithAliases, DiffWithAliases,
// DurWithAliases): an abbreviation resolved through an alias does not warn.
// Each warning's hint names ZoneAliasesEnvVar, which the CLI reads for every
// command; library callers pass the equivalent map instead.
func ZoneAmbiguityWarningsWithAliases(source string, aliases map[string]string) []string {
	parsed, err := parseDateTimeOrUnixDetailed(source, time.Local, sharedParseOptions(aliases, true))
	if err != nil {
		return nil
	}
	return appendSourceWarnings(nil, parsed.zones)
}

// ambiguityWarning renders the selected fixed definition using the established
// wording and delimiter also consumed by downstream clients.
func ambiguityWarning(token string, definition ZoneDefinition) string {
	if definition.Ambiguous == "" {
		return ""
	}
	upper := strings.ToUpper(token)
	return fmt.Sprintf("%s is ambiguous: using %s (UTC%s), not %s; set %s=\"%s=<IANA zone>\" to override",
		upper, definition.Description, FormatUTCOffset(definition.Offset), definition.Ambiguous, ZoneAliasesEnvVar, upper)
}

// zonelessWarning reports a date/time that was read as local time because it
// names no zone; relative words and Unix timestamps are unaffected by a zone
// and yield an empty string.
func zonelessWarning(source string, parsed parsedDateTime) string {
	if len(parsed.zones) > 0 || isUnixTimestamp(source) || ConvertRelativeDateToActual(source) != source {
		return ""
	}
	return fmt.Sprintf("%q has no time zone: using local time", source)
}

// appendDistinctWarning preserves order and nil when there are no warnings.
func appendDistinctWarning(warnings []string, message string) []string {
	if message != "" && !slices.Contains(warnings, message) {
		return append(warnings, message)
	}
	return warnings
}

// appendSourceWarnings uses successful parse provenance, never a resulting
// location's abbreviation or a second scanner over the input string.
func appendSourceWarnings(warnings []string, zones []sourceZone) []string {
	for _, zone := range zones {
		if zone.kind == sourceAbbreviation && zone.alias == "" {
			warnings = appendDistinctWarning(warnings, ambiguityWarning(zone.token, zone.definition))
		}
	}
	return warnings
}
