package DateTimeMate

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// ZoneAmbiguityWarnings returns distinct warnings for explicit ambiguous zone
// abbreviations, in input field order, using the same grammar and built-in
// definitions as Reformat, Diff, and Dur. It returns nil for invalid input or
// when no warning applies, and never prints diagnostics. Check the operation's
// error first: an empty warning list is not a validity check.
//
// The retained DTMATE_TZ_ALIASES hint applies only to the tz CLI. This function
// ignores that setting and converter custom maps. For another interpretation
// in shared parsing, supply a numeric-offset-only date/time or first convert
// with a TimeZoneConverter configured with an IANA zone or alias.
func ZoneAmbiguityWarnings(source string) []string {
	parsed, err := parseDateTimeOrUnixDetailed(source, time.Local, parseOptions{quiet: true})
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
