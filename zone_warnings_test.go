package DateTimeMate

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
)

const warningEST = `EST is ambiguous: using Eastern Standard Time (North America) (UTC-05:00), not Australian Eastern Standard Time (UTC+10); set DTMATE_TZ_ALIASES="EST=<IANA zone>" to override`
const warningPST = `PST is ambiguous: using Pacific Standard Time (UTC-08:00), not Philippine Standard Time (UTC+8); set DTMATE_TZ_ALIASES="PST=<IANA zone>" to override`
const warningCST = `CST is ambiguous: using Central Standard Time (North America) (UTC-06:00), not China Standard Time (UTC+8), Cuba Standard Time (UTC-5); set DTMATE_TZ_ALIASES="CST=<IANA zone>" to override`
const warningCDT = `CDT is ambiguous: using Central Daylight Time (North America) (UTC-05:00), not Cuba Daylight Time (UTC-4); set DTMATE_TZ_ALIASES="CDT=<IANA zone>" to override`

func TestZoneAmbiguityWarnings(t *testing.T) {
	for _, host := range []string{"UTC", "America/New_York", "Asia/Shanghai"} {
		t.Run(host, func(t *testing.T) {
			withZoneHost(t, host)
			t.Setenv(ZoneAliasesEnvVar, "CST=Asia/Shanghai")
			for _, tc := range []struct{ zone, offset, warning string }{{"EST", "-0500", warningEST}, {"PST", "-0800", warningPST}, {"CST", "-0600", warningCST}} {
				for _, source := range []string{
					"2026-12-02 06:20:19 " + tc.zone,
					"Wed Dec  2 06:20:19 " + tc.zone + " 2026",
					"Dec 2 06:20:19.123456789 " + tc.zone + " 2026",
					"Wed, 02 Dec 2026 06:20:19 " + tc.zone,
					"02 Dec 26 06:20 " + tc.zone,
					"Wednesday, 02-Dec-26 06:20:19 " + tc.zone,
					"2026-12-02 06:20:19 " + tc.offset + " " + tc.zone,
					"  2026-12-02 06:20:19 " + strings.ToLower(tc.zone) + "  ",
				} {
					if got := ZoneAmbiguityWarnings(source); !reflect.DeepEqual(got, []string{tc.warning}) {
						t.Errorf("%q: %v", source, got)
					}
				}
			}
			for _, source := range []string{
				"2026-12-02 06:20:19 MST", "2026-12-02 06:20:19 UTC",
				"2026-12-02T06:20:19-05:00", "2026-12-02 06:20:19", "1796200000", "today", "now", "yesterday", "tomorrow",
				"", "invalid", "2026-02-30 06:20:19 EST", "2026-12-02 06:20:19 +0100 EST", "2026-12-02 06:20:19 +0100 XYZ", "2026-12-02 06:20:19 +0100 UTC",
			} {
				if got := ZoneAmbiguityWarnings(source); got != nil {
					t.Errorf("%q: want nil, got %v", source, got)
				}
			}
		})
	}
}

func TestConverterWarningsFollowResolution(t *testing.T) {
	withZoneHost(t, "America/New_York")
	conv := setupConverter()
	for _, tc := range []struct {
		source, target string
		want           []string
	}{
		{"Wed Dec  2 06:20:19 EST 2026", "UTC", []string{warningEST}},
		{"Dec 2 06:20:19 EST 2026", "EST", []string{warningEST}},
		{"2026-12-02 06:20:19 EST", "PST", []string{warningPST, warningEST}},
		{"2026-12-02 06:20:19 EST EST", "UTC", []string{warningEST}},
		{"2026-12-02 06:20:19 EST CDT", "PST", []string{warningPST, warningEST, warningCDT}},
		{"2026-12-02 06:20:19 -0500 EST", "UTC", []string{warningEST}},
		{"2026-12-02 06:20:19 UTC", "America/New_York", nil},
		{"2026-12-02 06:20:19 America/New_York", "UTC", nil},
		{"2026-12-02 06:20:19 EST5EDT", "UTC", nil},
		{"2026-12-02T06:20:19-05:00", "UTC", nil},
		{"2026-12-02 06:20:19", "UTC", nil},
		{"1796200000", "UTC", nil}, {"now", "UTC", nil},
		{"invalid", "EST", nil}, {"", "EST", nil},
		{"2026-12-02 06:20:19 EST", "Invalid/Nowhere", nil},
		{"2026-12-02 06:20:19 EST", "", nil},
		{"2026-12-02 06:20:19 +0100 EST", "CST", nil},
		{"2026-12-02 06:20:19 +0100 XYZ", "CST", nil},
		{"1950-01-01 06:20:19 EST", "CST", nil},
	} {
		if got := conv.Warnings(tc.source, tc.target); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Warnings(%q,%q)=%v, want %v", tc.source, tc.target, got, tc.want)
		}
	}
	conv.AllowPre1970 = true
	if got := conv.Warnings("1950-01-01 06:20:19 EST", "UTC"); !reflect.DeepEqual(got, []string{warningEST}) {
		t.Errorf("allowed pre-1970: %v", got)
	}
	// Without a map, EST is an IANA target, but an explicit EST source still
	// selects the built-in source fallback. Target warnings must follow policy.
	for _, defs := range []map[string]ZoneDefinition{nil, {"MST": {Offset: -25200}}} {
		c := NewTimeZoneConverter(TimeZoneConverterWithZoneAbbrevs(defs))
		if got := c.Warnings("2026-12-02T06:20:19Z", "EST"); got != nil {
			t.Errorf("IANA target inferred a table warning: %v", got)
		}
		if got := c.Warnings("Wed Dec  2 06:20:19 CST 2026", "UTC"); !reflect.DeepEqual(got, []string{warningCST}) {
			t.Errorf("built-in source fallback: %v", got)
		}
		if got := c.Warnings("2026-12-02 06:20:19 EST", "WITA"); got != nil {
			t.Errorf("unresolvable target: %v", got)
		}
	}
}

func TestConverterWarningAliasesAndCustomDefinitions(t *testing.T) {
	const customWarning = `CST is ambiguous: using Custom Central Time (UTC+02:00), not Custom alternate (UTC+09:00); set DTMATE_TZ_ALIASES="CST=<IANA zone>" to override`
	definitions := map[string]ZoneDefinition{"CST": {Offset: 7200, Description: "Custom Central Time", Ambiguous: "Custom alternate (UTC+09:00)"}}
	aliases := map[string]string{}
	conv := NewTimeZoneConverter(TimeZoneConverterWithZoneAbbrevs(definitions), TimeZoneConverterWithAliases(aliases))
	sources := []string{"2026-12-02 06:20:19 CST", "Wed, 02 Dec 2026 06:20:19 CST", "Wed Dec  2 06:20:19 CST 2026", "Dec 2 06:20:19 CST 2026", "2026-12-02 06:20:19 +0200 CST"}
	before := maps.Clone(definitions)
	for _, source := range sources {
		if got := conv.Warnings(source, "UTC"); !reflect.DeepEqual(got, []string{customWarning}) {
			t.Errorf("custom source %q: %v", source, got)
		}
		if got := conv.Warnings(source, "CST"); !reflect.DeepEqual(got, []string{customWarning}) {
			t.Errorf("custom target/source dedup: %v", got)
		}
	}
	if !reflect.DeepEqual(before, definitions) || len(aliases) != 0 {
		t.Fatal("warning collection changed maps")
	}
	aliases["CST"] = "Asia/Shanghai"
	for _, source := range sources[:4] {
		if got := conv.Warnings(source, "CST"); got != nil {
			t.Errorf("actual alias was not suppressed: %v", got)
		}
		if got := ZoneAmbiguityWarnings(source); !reflect.DeepEqual(got, []string{warningCST}) {
			t.Errorf("shared warning used converter policy: %v", got)
		}
	}
	if got := conv.Warnings(sources[4], "UTC"); got != nil {
		t.Errorf("alias/offset contradiction: %v", got)
	}
	// A configured alias for another field does not suppress the EST warning.
	if got := conv.Warnings("2026-12-02 06:20:19 EST", "CST"); !reflect.DeepEqual(got, []string{warningEST}) {
		t.Errorf("unrelated alias: %v", got)
	}
	aliases["CST"] = "Invalid/Nowhere"
	for _, source := range sources {
		if got := conv.Warnings(source, "UTC"); got != nil {
			t.Errorf("invalid source alias: %v", got)
		}
	}
	if got := conv.Warnings("2026-12-02 06:20:19 EST", "CST"); got != nil {
		t.Errorf("invalid target alias: %v", got)
	}
	conv.Aliases = map[string]string{"IST": "Asia/Jerusalem"}
	if got := conv.Warnings("2024-01-15 14:00:00 +0200 IST", "UTC"); got != nil {
		t.Errorf("agreeing numeric alias: %v", got)
	}
	if got := conv.Warnings("2024-01-15 14:00:00 +0300 IST", "EST"); got != nil {
		t.Errorf("disagreeing numeric alias: %v", got)
	}
	if !reflect.DeepEqual(before, definitions) {
		t.Error("custom map changed")
	}
}

func TestAddedAbbreviationsWarningPolicy(t *testing.T) {
	for _, zone := range []string{"MSK", "SAST", "WIB", "WITA", "WIT", "WAT", "CAT", "IDT", "HDT", "ChST"} {
		source := "Wed Dec  2 06:20:19 " + zone + " 2026"
		if got := ZoneAmbiguityWarnings(source); got != nil {
			t.Errorf("%s invented ambiguity: %v", zone, got)
		}
		if got := setupConverter().Warnings(source, zone); got != nil {
			t.Errorf("%s converter invented ambiguity: %v", zone, got)
		}
		key := strings.ToUpper(zone)
		custom := ZoneDefinition{Offset: 3600, Description: "Caller definition", Ambiguous: "Caller alternative"}
		conv := NewTimeZoneConverter(TimeZoneConverterWithZoneAbbrevs(map[string]ZoneDefinition{key: custom}))
		want := fmt.Sprintf(`%s is ambiguous: using Caller definition (UTC+01:00), not Caller alternative; set DTMATE_TZ_ALIASES="%s=<IANA zone>" to override`, key, key)
		if got := conv.Warnings(source, "UTC"); !reflect.DeepEqual(got, []string{want}) {
			t.Errorf("%s custom: %v", zone, got)
		}
		conv.Aliases = map[string]string{key: "Asia/Shanghai"}
		if got := conv.Warnings(source, zone); got != nil {
			t.Errorf("%s alias: %v", zone, got)
		}
	}
}

// TestSharedParsingAliases checks that Reformat, Diff, Dur, and the shared
// warning helper resolve abbreviations through caller aliases, follow the
// alias zone's DST rules, and leave unaliased abbreviations on the table.
func TestSharedParsingAliases(t *testing.T) {
	withZoneHost(t, "UTC")
	aliases := map[string]string{"EST": "America/New_York", "CST": "Asia/Shanghai"}
	before := maps.Clone(aliases)
	const layout = "%F %T %z %Z"
	for _, tc := range []struct {
		source           string
		aliases          map[string]string
		want             string
		warnings         []string
		errorContains    string
		errorIsBadTZName bool
	}{
		{source: "2026-07-04 12:00:00 EST", want: "2026-07-04 12:00:00 -0500 EST", warnings: []string{warningEST}},
		{source: "2026-07-04 12:00:00 EST", aliases: aliases, want: "2026-07-04 12:00:00 -0400 EDT"},
		{source: "Wed Dec  2 06:20:19 cst 2026", aliases: aliases, want: "2026-12-02 06:20:19 +0800 CST"},
		{source: "Wed, 02 Dec 2026 06:20:19 CST", aliases: aliases, want: "2026-12-02 06:20:19 +0800 CST"},
		{source: "2026-12-02 06:20:19 +0800 CST", aliases: aliases, want: "2026-12-02 06:20:19 +0800 CST"},
		{source: "2026-12-02 06:20:19 PST", aliases: aliases, want: "2026-12-02 06:20:19 -0800 PST", warnings: []string{warningPST}},
		{source: "2026-12-02 06:20:19 +0100 CST", aliases: aliases, errorContains: "source names both"},
		{source: "2026-12-02 06:20:19 EST", aliases: map[string]string{"EST": "Invalid/Nowhere"}, errorIsBadTZName: true},
		{source: "2026-12-02 06:20:19 PST", aliases: map[string]string{"EST": "Invalid/Nowhere"}, want: "2026-12-02 06:20:19 -0800 PST", warnings: []string{warningPST}},
	} {
		got, err := ReformatWithAliases(tc.source, layout, tc.aliases)
		switch {
		case tc.errorContains != "" || tc.errorIsBadTZName:
			if err == nil || (tc.errorIsBadTZName && !errors.Is(err, ErrInvalidTimezone)) || !strings.Contains(err.Error(), tc.errorContains) {
				t.Errorf("%q %v: err=%v, want %q", tc.source, tc.aliases, err, tc.errorContains)
			}
		case err != nil:
			t.Errorf("%q %v: %v", tc.source, tc.aliases, err)
		case got != tc.want:
			t.Errorf("%q %v: got %q, want %q", tc.source, tc.aliases, got, tc.want)
		}
		if warnings := ZoneAmbiguityWarningsWithAliases(tc.source, tc.aliases); !reflect.DeepEqual(warnings, tc.warnings) {
			t.Errorf("%q %v: warnings %v, want %v", tc.source, tc.aliases, warnings, tc.warnings)
		}
	}

	diff := NewDiff(DiffWithStart("2026-12-02 06:20:19 CST"), DiffWithEnd("2026-12-02 06:20:19 UTC"))
	if _, d, err := diff.CalculateDiff(); err != nil || d != -6*time.Hour {
		t.Errorf("diff without aliases: %v %v", d, err)
	}
	diff.Aliases = aliases
	if _, d, err := diff.CalculateDiff(); err != nil || d != 8*time.Hour {
		t.Errorf("diff with aliases: %v %v", d, err)
	}
	if _, _, err := NewDiff(DiffWithStart("2026-12-02 06:20:19 EST"), DiffWithEnd("now"), DiffWithAliases(map[string]string{"EST": "Invalid/Nowhere"})).CalculateDiff(); !errors.Is(err, ErrInvalidTimezone) {
		t.Errorf("diff invalid alias: %v", err)
	}

	// 01:30 EST plus one hour crosses the 2026-03-08 spring-forward transition
	// only when EST follows America/New_York; Until must use the same policy.
	for _, tc := range []struct {
		aliases map[string]string
		want    []string
	}{
		{nil, []string{"2026-03-08 02:30:00 -0500 EST", "2026-03-08 03:30:00 -0500 EST"}},
		{aliases, []string{"2026-03-08 03:30:00 -0400 EDT"}},
	} {
		dur := NewDur(DurWithFrom("2026-03-08 01:30:00 EST"), DurWithDur("1h"), DurWithUntil("2026-03-08 03:30:00 EST"), DurWithAliases(tc.aliases))
		if got, err := dur.Add(); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("dur aliases %v: got %v %v, want %v", tc.aliases, got, err, tc.want)
		}
	}
	if !reflect.DeepEqual(before, aliases) {
		t.Error("shared parsing changed the alias map")
	}
}

// TestWarningHelpersQuiet uses a child process so stdout/stderr and the process
// environment can be checked without redirecting globals in the test runner.
func TestWarningHelpersQuiet(t *testing.T) {
	const marker = "DTMATE_TEST_QUIET_WARNINGS"
	if os.Getenv(marker) == "1" {
		originalLocal, originalEnv := time.Local, os.Environ()
		conv := setupConverter()
		definitions := maps.Clone(conv.ZoneAbbrevs)
		if got := ZoneAmbiguityWarnings("01/02/2026 06:20:19"); got != nil {
			t.Fatal(got)
		}
		if got := conv.Warnings("01/02/2026 06:20:19 EST", "UTC"); !reflect.DeepEqual(got, []string{warningEST}) {
			t.Fatal(got)
		}
		if got := conv.Warnings("01/02/2026 06:20:19 EST", "Invalid/Nowhere"); got != nil {
			t.Fatal(got)
		}
		if got := ZoneAmbiguityWarnings("2026-12-02 06:20:19 EST"); !reflect.DeepEqual(got, []string{warningEST}) {
			t.Fatal(got)
		}
		if _, err := Reformat("2026-12-02 06:20:19 EST", "%s"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := NewDiff(DiffWithStart("2026-12-02 06:20:19 EST"), DiffWithEnd("2026-12-02 07:20:19 EST")).CalculateDiff(); err != nil {
			t.Fatal(err)
		}
		if _, err := NewDur(DurWithFrom("2026-12-02 06:20:19 EST"), DurWithDur("1h")).Add(); err != nil {
			t.Fatal(err)
		}
		if originalLocal != time.Local || !reflect.DeepEqual(originalEnv, os.Environ()) || !reflect.DeepEqual(definitions, conv.ZoneAbbrevs) {
			t.Fatal("warning helper mutated state")
		}
		os.Exit(0)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(executable, "-test.run=^TestWarningHelpersQuiet$")
	for _, variable := range os.Environ() {
		if strings.HasPrefix(variable, marker+"=") || strings.HasPrefix(variable, DateOrderEnvVar+"=") || strings.HasPrefix(variable, "TZ=") {
			continue
		}
		child.Env = append(child.Env, variable)
	}
	child.Env = append(child.Env, marker+"=1", "TZ=America/New_York")
	var stdout, stderr bytes.Buffer
	child.Stdout, child.Stderr = &stdout, &stderr
	if err := child.Run(); err != nil {
		t.Fatalf("quiet helper: %v, stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("warning helpers printed stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func ExampleZoneAmbiguityWarnings() {
	source := "Wed Dec  2 06:20:19 EST 2026"
	formatted, err := Reformat(source, "%Y-%m-%dT%H:%M:%S %z %Z")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(formatted)
	for _, warning := range ZoneAmbiguityWarnings(source) {
		fmt.Println(warning)
	}
	// Output:
	// 2026-12-02T06:20:19 -0500 EST
	// EST is ambiguous: using Eastern Standard Time (North America) (UTC-05:00), not Australian Eastern Standard Time (UTC+10); set DTMATE_TZ_ALIASES="EST=<IANA zone>" to override
}
