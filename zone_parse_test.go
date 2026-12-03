package DateTimeMate

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// withZoneHost runs serially and restores time.Local even when an assertion
// fails. Callers and their ancestors must never use t.Parallel.
func withZoneHost(t *testing.T, name string) {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = old })
}

// assertZoneParse checks both the input wall clock and an independently
// specified offset/instant, through the shared parser, Reformat, and tz.
func assertZoneParse(t *testing.T, source, wall, name string, offset int) {
	t.Helper()
	neutral, err := time.Parse("2006-01-02 15:04:05.999999999", wall)
	if err != nil {
		t.Fatal(err)
	}
	wantInstant := neutral.Add(-time.Duration(offset) * time.Second)
	parsed, err := parseDateTimeOrUnix(source, nil)
	if err != nil {
		t.Fatalf("parse %q: %v", source, err)
	}
	actualName, actualOffset := parsed.Zone()
	if parsed.Format("2006-01-02 15:04:05.999999999") != wall || actualName != name || actualOffset != offset || !parsed.Equal(wantInstant) {
		t.Errorf("%q = %s, want wall %s, %s offset %d, instant %s", source, parsed, wall, name, offset, wantInstant)
	}
	formatted, err := Reformat(source, "%Y-%m-%dT%H:%M:%S %z %Z")
	if err != nil {
		t.Fatal(err)
	}
	wantFormat := neutral.Format("2006-01-02T15:04:05") + " " + strings.ReplaceAll(FormatUTCOffset(offset), ":", "") + " " + name
	if formatted != wantFormat {
		t.Errorf("Reformat(%q)=%q, want %q", source, formatted, wantFormat)
	}
	converted, err := setupConverter().ConvertTimeZone(source, "UTC")
	if err != nil {
		t.Fatalf("tz %q: %v", source, err)
	}
	if !converted.Equal(wantInstant) {
		t.Errorf("tz %q = %s, want %s", source, converted, wantInstant)
	}
}

func TestAbbreviationParsingAcrossHosts(t *testing.T) {
	for _, host := range []string{"UTC", "America/New_York", "Asia/Shanghai", "Europe/Moscow"} {
		t.Run(host, func(t *testing.T) {
			withZoneHost(t, host)
			for _, source := range []string{
				"Wed Dec  2 06:20:19 EST 2026", "Wed Dec 2 06:20:19 EST 2026",
				"Wed, 02 Dec 2026 06:20:19 EST", "2026-12-02 06:20:19 EST",
				"Dec 2 06:20:19 EST 2026", "Wednesday, 02-Dec-26 06:20:19 EST",
				"Wednesday, 02-Dec-2026 06:20:19 EST", "2026-12-02 06:20:19 -0500 EST",
			} {
				assertZoneParse(t, source, "2026-12-02 06:20:19", "EST", -18000)
			}
			assertZoneParse(t, "02 Dec 26 06:20 EST", "2026-12-02 06:20:00", "EST", -18000)
			for _, source := range []string{"2026-12-02 06:20:19.123456789 EST", "Dec 2 06:20:19.123456789 EST 2026", "Wed Dec  2 06:20:19.123456789 EST 2026"} {
				assertZoneParse(t, source, "2026-12-02 06:20:19.123456789", "EST", -18000)
			}
			for _, tc := range []struct {
				zone   string
				offset int
			}{
				{"PST", -28800}, {"MST", -25200}, {"CST", -21600}, {"BST", 3600}, {"JST", 32400}, {"CET", 3600},
				{"IST", 19800}, {"NST", -12600}, {"CHAST", 45900}, {"UTC", 0}, {"GMT", 0}, {"UT", 0}, {"WET", 0},
			} {
				assertZoneParse(t, "Wed Dec  2 06:20:19 "+tc.zone+" 2026", "2026-12-02 06:20:19", tc.zone, tc.offset)
			}
			for _, source := range []string{"2026-07-02 06:20:19 EST", "Jul 2 06:20:19 EST 2026"} {
				assertZoneParse(t, source, "2026-07-02 06:20:19", "EST", -18000)
			}
			for _, source := range []string{"2026-12-02 06:20:19 EDT", "Dec 2 06:20:19 EDT 2026"} {
				assertZoneParse(t, source, "2026-12-02 06:20:19", "EDT", -14400)
			}
			for _, tc := range []struct {
				zone   string
				offset int
			}{{"MSK", 10800}, {"IDT", 10800}, {"ChST", 36000}} {
				source := "Wed Dec  2 06:20:19 " + tc.zone + " 2026"
				assertZoneParse(t, source, "2026-12-02 06:20:19", strings.ToUpper(tc.zone), tc.offset)
				utc := time.Date(2026, 12, 2, 6, 20, 19, 0, time.UTC).Add(-time.Duration(tc.offset) * time.Second)
				_, difference, err := NewDiff(DiffWithStart(source), DiffWithEnd(utc.Add(time.Hour).Format(time.RFC3339))).CalculateDiff()
				if err != nil || difference != time.Hour {
					t.Errorf("%s diff = %v, %v", tc.zone, difference, err)
				}
				dur := NewDur(DurWithFrom(source), DurWithDur("1h"), DurWithOutputFormat("%Y-%m-%d %H:%M:%S %z %Z"))
				for _, add := range []bool{true, false} {
					var got []string
					var err error
					clock := "07:20:19"
					if add {
						got, err = dur.Add()
					} else {
						got, err = dur.Sub()
						clock = "05:20:19"
					}
					want := "2026-12-02 " + clock + " " + strings.ReplaceAll(FormatUTCOffset(tc.offset), ":", "") + " " + strings.ToUpper(tc.zone)
					if err != nil || !slices.Equal(got, []string{want}) {
						t.Errorf("%s dur: %v, %v; want %s", tc.zone, got, err, want)
					}
				}
			}
			assertZoneParse(t, "2026-07-02 06:20:19 IDT", "2026-07-02 06:20:19", "IDT", 10800)
			for _, tc := range []struct{ zone, want string }{{"MST", "08:46:12"}, {"BST", "00:46:12"}, {"PST", "09:46:12"}, {"CST", "07:46:12"}} {
				got, err := setupConverter().ConvertTimeZone("Wed Dec  2 06:46:12 "+tc.zone+" 2026", "EST5EDT")
				if err != nil || got.Format("15:04:05 MST") != tc.want+" EST" {
					t.Errorf("%s to EST5EDT: %s, %v", tc.zone, got, err)
				}
			}
		})
	}
}

func TestAbbreviationIgnoresSyntheticLocalZones(t *testing.T) {
	old := time.Local
	t.Cleanup(func() { time.Local = old })
	time.Local = time.FixedZone("XYZ", 3600)
	for _, source := range []string{"2026-12-02 06:20:19 XYZ", "Dec 2 06:20:19 XYZ 2026", "2026-12-02 06:20:19 +0100 XYZ"} {
		if _, err := Reformat(source, "%s"); err == nil || !strings.Contains(err.Error(), `zone abbreviation "XYZ" is not resolvable in this input position`) {
			t.Errorf("%q: %v", source, err)
		}
	}
	for _, name := range []string{"GMT", "UTC", "WET", "UT"} {
		time.Local = time.FixedZone(name, 3600)
		assertZoneParse(t, "2026-12-02 06:20:19 "+name, "2026-12-02 06:20:19", name, 0)
	}
}

func TestAbbreviationOffsetContradictionsAreTerminal(t *testing.T) {
	withZoneHost(t, "America/New_York")
	for _, fields := range []string{"+0000 EST", "+0100 EST", "-0400 EST", "+0100 XYZ", "+0100 UTC", "-0500 GMT", "+0530 IDT", "+0100 +0200"} {
		source := "2026-12-02 06:20:19 " + fields
		t.Run(fields, func(t *testing.T) {
			if _, err := Reformat(source, "%s"); err == nil {
				t.Error("Reformat accepted contradiction")
			}
			if _, err := setupConverter().ConvertTimeZone(source, "UTC"); err == nil {
				t.Error("tz accepted contradiction")
			}
			for _, second := range []bool{false, true} {
				start, end := source, "2026-12-03T00:00:00Z"
				if second {
					start, end = end, start
				}
				if _, _, err := NewDiff(DiffWithStart(start), DiffWithEnd(end)).CalculateDiff(); err == nil {
					t.Error("diff accepted contradiction")
				}
			}
			for _, until := range []bool{false, true} {
				from, end := source, ""
				if until {
					from, end = "2026-12-01T00:00:00Z", source
				}
				if _, err := NewDur(DurWithFrom(from), DurWithUntil(end), DurWithDur("1h")).Add(); err == nil {
					t.Error("dur accepted contradiction")
				}
			}
		})
	}
	for _, source := range []string{"2026-12-02 06:20:19 -0500 EST", "2026-12-02 06:20:19 -0500 est"} {
		assertZoneParse(t, source, "2026-12-02 06:20:19", "EST", -18000)
	}
	assertZoneParse(t, "2026-12-02 06:20:19 +0000 UTC", "2026-12-02 06:20:19", "UTC", 0)
	assertZoneParse(t, "2026-12-02 06:20:19 +0530 IST", "2026-12-02 06:20:19", "IST", 19800)
	for _, source := range []string{"2026-02-30 06:20:19 EST", "Wed, 02 Dec 2026 06:61:19 EST", "Dec 2 06:20:61 EST 2026"} {
		if _, err := setupConverter().ConvertTimeZone(source, "UTC"); err == nil {
			t.Errorf("tz accepted invalid date: %q", source)
		}
	}
}

func TestFixedAbbreviationArithmetic(t *testing.T) {
	withZoneHost(t, "America/New_York")
	for _, endpoints := range [][2]string{
		{"Wed Dec  2 06:20:19 EST 2026", "Wed Dec  2 07:20:19 EST 2026"},
		{"Wed Dec  2 06:20:19 EST 2026", "2026-12-02T12:20:19Z"},
	} {
		_, got, err := NewDiff(DiffWithStart(endpoints[0]), DiffWithEnd(endpoints[1])).CalculateDiff()
		if err != nil || got != time.Hour {
			t.Errorf("diff = %v, %v", got, err)
		}
	}
	dur := NewDur(DurWithFrom("2026-03-07 12:00:00 EST"), DurWithDur("1D"), DurWithUntil("2026-03-09T17:00:00Z"), DurWithOutputFormat("%Y-%m-%d %H:%M:%S %z %Z"))
	got, err := dur.Add()
	want := []string{"2026-03-08 12:00:00 -0500 EST", "2026-03-09 12:00:00 -0500 EST"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("dur across DST = %v, %v; want %v", got, err, want)
	}
	dur.From = "2026-03-09 12:00:00 EST"
	dur.Until = "2026-03-07T17:00:00Z"
	got, err = dur.Sub()
	want = []string{"2026-03-08 12:00:00 -0500 EST", "2026-03-07 12:00:00 -0500 EST"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("subtract across DST = %v, %v; want %v", got, err, want)
	}
}

func TestConverterSourcePolicyAndMetadata(t *testing.T) {
	withZoneHost(t, "UTC")
	t.Setenv(ZoneAliasesEnvVar, "CST=Asia/Shanghai")
	shapes := []string{"2026-12-02 06:20:19 %s", "Wed, 02 Dec 2026 06:20:19 %s", "Wed Dec  2 06:20:19 %s 2026", "Dec 2 06:20:19 %s 2026"}
	for _, zone := range []string{"CST", "MSK", "IDT", "ChST", "WITA"} {
		key := strings.ToUpper(zone)
		for _, policy := range []string{"custom", "alias over custom"} {
			definitions := map[string]ZoneDefinition{key: {Offset: 7200, Description: "Custom meaning", Ambiguous: "Reviewed alternative"}}
			aliases := map[string]string{}
			offset := 7200
			if policy == "alias over custom" {
				aliases[key] = "Asia/Shanghai"
				offset = 28800
			}
			oldDefinitions, oldAliases := maps.Clone(definitions), maps.Clone(aliases)
			conv := NewTimeZoneConverter(TimeZoneConverterWithZoneAbbrevs(definitions), TimeZoneConverterWithAliases(aliases))
			for _, shape := range shapes {
				source := fmt.Sprintf(shape, zone)
				parsed, err := conv.parseSourceTimeDetailed(source, false)
				if err != nil {
					t.Fatalf("%s %q: %v", policy, source, err)
				}
				want := time.Date(2026, 12, 2, 6, 20, 19, 0, time.UTC).Add(-time.Duration(offset) * time.Second)
				if !parsed.time.Equal(want) || len(parsed.zones) != 1 {
					t.Fatalf("%s %q: %+v, want %s and one field", policy, source, parsed, want)
				}
				field := parsed.zones[0]
				if field.kind != sourceAbbreviation || field.token != zone || field.offset != offset {
					t.Errorf("field = %+v", field)
				}
				if policy == "custom" && field.definition != definitions[key] {
					t.Errorf("lost selected definition: %+v", field)
				}
				if policy == "alias over custom" && field.alias != "Asia/Shanghai" {
					t.Errorf("lost selected alias: %+v", field)
				}
				// Target UTC retains existing IANA fallback with a partial custom map.
				converted, err := conv.ConvertTimeZone(source, "UTC")
				if err != nil || !converted.Equal(want) {
					t.Errorf("ConvertTimeZone = %s, %v", converted, err)
				}
			}
			if !reflect.DeepEqual(definitions, oldDefinitions) || !reflect.DeepEqual(aliases, oldAliases) {
				t.Error("caller maps mutated")
			}
		}
	}
	// Environment aliases do not affect shared parsing.
	assertZoneParse(t, "2026-12-02 06:20:19 CST", "2026-12-02 06:20:19", "CST", -21600)
	for _, definitions := range []map[string]ZoneDefinition{nil, {"CST": {Offset: 7200}}} {
		old := maps.Clone(definitions)
		conv := NewTimeZoneConverter(TimeZoneConverterWithZoneAbbrevs(definitions))
		for _, shape := range shapes {
			source := fmt.Sprintf(shape, "WITA")
			got, err := conv.ConvertTimeZone(source, "UTC")
			want := time.Date(2026, 12, 1, 22, 20, 19, 0, time.UTC)
			if err != nil || !got.Equal(want) {
				t.Errorf("nil/partial source fallback: %s, %v", got, err)
			}
		}
		if _, err := conv.ConvertTimeZone("2026-12-02T00:00:00Z", "WITA"); err == nil {
			t.Error("target unexpectedly used built-in source fallback")
		}
		// CET remains an IANA target when absent from the caller's map,
		// even though source fields now have a fixed built-in fallback.
		cet, err := conv.ConvertTimeZone("2026-07-02T00:00:00Z", "CET")
		_, cetOffset := cet.Zone()
		if err != nil || cetOffset != 7200 {
			t.Errorf("nil/partial target CET = %s, %v; want IANA summer +02:00", cet, err)
		}
		if !reflect.DeepEqual(definitions, old) {
			t.Error("source fallback mutated map")
		}
	}
	aliases := map[string]string{"IST": "Asia/Jerusalem"}
	conv := NewTimeZoneConverter(TimeZoneConverterWithAliases(aliases))
	source := "2024-01-15 14:00:00 +0200 IST"
	got, err := conv.ConvertTimeZone(source, "UTC")
	if err != nil || !got.Equal(time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("aliased numeric round trip: %s, %v", got, err)
	}
	if _, err := setupConverter().ConvertTimeZone(source, "UTC"); err == nil {
		t.Error("built-in IST accepted Israel offset")
	}
	for _, source := range []string{"2024-01-15 14:00:00 +0300 IST", "2024-07-15 14:00:00 +0200 IST"} {
		if _, err := conv.ConvertTimeZone(source, "UTC"); err == nil {
			t.Errorf("aliased contradiction accepted: %q", source)
		}
	}
	for _, shape := range shapes {
		bad := NewTimeZoneConverter(TimeZoneConverterWithAliases(map[string]string{"CST": "Invalid/Nowhere"}))
		if _, err := bad.ConvertTimeZone(fmt.Sprintf(shape, "CST"), "UTC"); err == nil || !strings.Contains(err.Error(), "alias CST=Invalid/Nowhere") {
			t.Errorf("invalid alias fell back: %v", err)
		}
	}
}

func TestSourceMetadataDistinguishesExplicitFields(t *testing.T) {
	withZoneHost(t, "America/New_York")
	for _, tc := range []struct {
		source string
		kinds  []sourceZoneKind
		tokens []string
	}{
		{"2026-12-02 06:20:19 EST", []sourceZoneKind{sourceAbbreviation}, []string{"EST"}},
		{"Dec 2 06:20:19 EST 2026", []sourceZoneKind{sourceAbbreviation}, []string{"EST"}},
		{"2026-12-02 06:20:19 -0500 EST", []sourceZoneKind{sourceNumeric, sourceAbbreviation}, []string{"-0500", "EST"}},
		{"2026-12-02T06:20:19-05:00", []sourceZoneKind{sourceNumeric}, []string{"-05:00"}},
		{"2026-12-02T06:20:19Z", []sourceZoneKind{sourceNumeric}, []string{"Z"}},
		{"2026-12-02 06:20:19 +08", []sourceZoneKind{sourceNumeric}, []string{"+08"}},
		{"2026-12-02 06:20:19", nil, nil}, {"1796200000", nil, nil}, {"today", nil, nil},
	} {
		parsed, err := parseDateTimeOrUnixDetailed(tc.source, time.Local, parseOptions{})
		if err != nil {
			t.Fatalf("%q: %v", tc.source, err)
		}
		if len(parsed.zones) != len(tc.kinds) {
			t.Fatalf("%q fields=%+v, want %v", tc.source, parsed.zones, tc.kinds)
		}
		for i, zone := range parsed.zones {
			if zone.kind != tc.kinds[i] || zone.token != tc.tokens[i] {
				t.Errorf("%q field %d: %+v", tc.source, i, zone)
			}
		}
	}
	for _, source := range []string{"2026-12-02 06:20:19 America/New_York", "2026-12-02 06:20:19 EST5EDT", "2026-12-02 06:20:19 Japan"} {
		parsed, err := setupConverter().parseSourceTimeDetailed(source, false)
		if err != nil || len(parsed.zones) != 1 || parsed.zones[0].kind != sourceIANA {
			t.Errorf("IANA %q: %+v, %v", source, parsed, err)
		}
	}
}

func TestConverterCustomNumericAgreement(t *testing.T) {
	withZoneHost(t, "UTC")
	conv := NewTimeZoneConverter(TimeZoneConverterWithZoneAbbrevs(map[string]ZoneDefinition{"CST": {Offset: 7200, Description: "Custom CST"}}))
	got, err := conv.ConvertTimeZone("2026-12-02 06:20:19 +0200 CST", "UTC")
	if err != nil || !got.Equal(time.Date(2026, 12, 2, 4, 20, 19, 0, time.UTC)) {
		t.Errorf("custom agreement = %s, %v", got, err)
	}
	if _, err := conv.ConvertTimeZone("2026-12-02 06:20:19 -0600 CST", "UTC"); err == nil {
		t.Error("custom offset conflict accepted built-in meaning")
	}
	// Configured numeric keys do not reinterpret a UnixDate year as a zone.
	conv.Aliases = map[string]string{"2026": "Invalid/Nowhere"}
	if _, err := conv.ConvertTimeZone("Wed Dec  2 06:20:19 EST 2026", "UTC"); err != nil {
		t.Errorf("year mistaken for configured alias: %v", err)
	}
}
