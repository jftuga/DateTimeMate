package DateTimeMate

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// reviewedZoneObservation separates archive evidence from fixed table policy.
// alternate explicitly records a reviewed offset that differs from the primary.
type reviewedZoneObservation struct {
	spelling  string
	offset    int
	zone      string
	primary   int
	alternate bool
}

// reviewed2026Zones records all 54 alphabetic (raw spelling, offset) pairs
// (48 spellings) across all 597 ianaZoneNames and every interval in
// [2026-01-01T00:00:00Z, 2027-01-01T00:00:00Z), from Go 1.27.4's archive:
// SHA-256 b2d18a7c8fa8142097a48c99609fb3c92db5ee98bc740294e57eab8ae9f94779.
// Primary offsets are independent expectations, not derived from definitions.
// See README's coverage provenance before editing these reviewed observations.
var reviewed2026Zones = []reviewedZoneObservation{
	{"ACDT", 37800, "Australia/Adelaide", 37800, false},
	{"ACST", 34200, "Australia/Adelaide", 34200, false},
	{"ADT", -10800, "America/Glace_Bay", -10800, false},
	{"AEDT", 39600, "Antarctica/Macquarie", 39600, false},
	{"AEST", 36000, "Antarctica/Macquarie", 36000, false},
	{"AKDT", -28800, "America/Anchorage", -28800, false},
	{"AKST", -32400, "America/Anchorage", -32400, false},
	{"AST", -14400, "America/Anguilla", -14400, false},
	{"AWST", 28800, "Australia/Perth", 28800, false},
	{"BST", 3600, "Europe/London", 3600, false},
	{"CAT", 7200, "Africa/Maputo", 7200, false},
	{"CDT", -18000, "America/Chicago", -18000, false},
	{"CDT", -14400, "America/Havana", -18000, true}, // Cuba daylight time
	{"CEST", 7200, "Africa/Ceuta", 7200, false},
	{"CET", 3600, "Africa/Algiers", 3600, false},
	{"CST", -21600, "America/Chicago", -21600, false},
	{"CST", -18000, "America/Havana", -21600, true}, // Cuba standard time
	{"CST", 28800, "Asia/Shanghai", -21600, true},   // China standard time
	{"ChST", 36000, "Pacific/Guam", 36000, false},
	{"EAT", 10800, "Africa/Addis_Ababa", 10800, false},
	{"EDT", -14400, "America/Detroit", -14400, false},
	{"EEST", 10800, "Africa/Cairo", 10800, false},
	{"EET", 7200, "Africa/Cairo", 7200, false},
	{"EST", -18000, "America/Atikokan", -18000, false},
	{"GMT", 0, "Africa/Abidjan", 0, false},
	{"HDT", -32400, "America/Adak", -32400, false},
	{"HKT", 28800, "Asia/Hong_Kong", 28800, false},
	{"HST", -36000, "America/Adak", -36000, false},
	{"IDT", 10800, "Asia/Jerusalem", 10800, false},
	{"IST", 19800, "Asia/Kolkata", 19800, false},
	{"IST", 3600, "Europe/Dublin", 19800, true},  // Irish standard time
	{"IST", 7200, "Asia/Jerusalem", 19800, true}, // Israel standard time
	{"JST", 32400, "Asia/Tokyo", 32400, false},
	{"KST", 32400, "Asia/Pyongyang", 32400, false},
	{"MDT", -21600, "America/Boise", -21600, false},
	{"MSK", 10800, "Europe/Moscow", 10800, false},
	{"MST", -25200, "America/Boise", -25200, false},
	{"NDT", -9000, "America/St_Johns", -9000, false},
	{"NST", -12600, "America/St_Johns", -12600, false},
	{"NZDT", 46800, "Antarctica/McMurdo", 46800, false},
	{"NZST", 43200, "Antarctica/McMurdo", 43200, false},
	{"PDT", -25200, "America/Los_Angeles", -25200, false},
	{"PKT", 18000, "Asia/Karachi", 18000, false},
	{"PST", -28800, "America/Los_Angeles", -28800, false},
	{"PST", 28800, "Asia/Manila", -28800, true}, // Philippine standard time
	{"SAST", 7200, "Africa/Johannesburg", 7200, false},
	{"SST", -39600, "Pacific/Midway", -39600, false},
	{"UTC", 0, "Etc/UTC", 0, false},
	{"WAT", 3600, "Africa/Lagos", 3600, false},
	{"WEST", 3600, "Atlantic/Canary", 3600, false},
	{"WET", 0, "Atlantic/Canary", 0, false},
	{"WIB", 25200, "Asia/Jakarta", 25200, false},
	{"WIT", 32400, "Asia/Jayapura", 32400, false},
	{"WITA", 28800, "Asia/Makassar", 28800, false},
}

// zoneObservation is one raw abbreviation/offset seen in an archive zone.
type zoneObservation struct {
	spelling string
	offset   int
	zone     string
}

// zoneCoverageReport keeps actionable failures separate from removals, which
// require review but never automatically delete definitions or expectations.
type zoneCoverageReport struct {
	uncovered, unreviewed, unloadable, removed []string
}

// compareZoneCoverage is pure: archive reading and table policy checks happen
// at the call sites. Raw spelling matters for lexical coverage; map lookup uses
// uppercase keys. Representatives explain findings but do not define identity.
func compareZoneCoverage(observed []zoneObservation, definitions map[string]ZoneDefinition, reviewed []reviewedZoneObservation, failed map[string]string) zoneCoverageReport {
	type pair struct {
		spelling string
		offset   int
	}
	known := make(map[pair]bool)
	seen := make(map[pair]bool)
	for _, r := range reviewed {
		known[pair{r.spelling, r.offset}] = true
	}
	var report zoneCoverageReport
	for _, o := range observed {
		p := pair{o.spelling, o.offset}
		seen[p] = true
		key := strings.ToUpper(o.spelling)
		if _, ok := definitions[key]; !ok {
			report.uncovered = append(report.uncovered, fmt.Sprintf("uncovered spelling %q (table key %s), observed in %s: add a reviewed definition", o.spelling, key, o.zone))
		}
		if !known[p] {
			report.unreviewed = append(report.unreviewed, fmt.Sprintf("unreviewed pair %q offset %+d seconds in %s: review meaning and primary offset before updating reviewed2026Zones", o.spelling, o.offset, o.zone))
		}
	}
	for zone, reason := range failed {
		report.unloadable = append(report.unloadable, fmt.Sprintf("cannot load %s from archive: %s", zone, reason))
	}
	for p := range known {
		if !seen[p] {
			report.removed = append(report.removed, fmt.Sprintf("reviewed pair %q offset %+d seconds no longer observed; review without automatically removing its definition", p.spelling, p.offset))
		}
	}
	for _, messages := range []*[]string{&report.uncovered, &report.unreviewed, &report.unloadable, &report.removed} {
		slices.Sort(*messages)
		*messages = slices.Compact(*messages)
	}
	return report
}

func TestReviewedZoneCoverage(t *testing.T) {
	oldLocal := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = oldLocal })
	definitions := LoadZoneDefinitions()
	observations := make([]zoneObservation, 0, len(reviewed2026Zones))
	for _, r := range reviewed2026Zones {
		observations = append(observations, zoneObservation{r.spelling, r.offset, r.zone})
		def, ok := definitions[strings.ToUpper(r.spelling)]
		if !ok {
			t.Errorf("missing definition for %s (%s)", r.spelling, r.zone)
			continue
		}
		if def.Offset != r.primary {
			t.Errorf("%s primary = %d, want %d", r.spelling, def.Offset, r.primary)
		}
		if r.alternate != (r.offset != r.primary) {
			t.Errorf("%s offset %d: incorrect reviewed-alternate marker", r.spelling, r.offset)
		}
		if r.alternate && def.Ambiguous == "" {
			t.Errorf("%s needs documented alternatives", r.spelling)
		}
	}
	report := compareZoneCoverage(observations, definitions, reviewed2026Zones, nil)
	if len(report.uncovered)+len(report.unreviewed)+len(report.unloadable)+len(report.removed) != 0 {
		t.Fatalf("reviewed inventory: %+v", report)
	}
	// Check layout lexing as well as trailing source/target table resolution.
	converter := NewTimeZoneConverter(TimeZoneConverterWithZoneAbbrevs(definitions))
	wall := time.Date(2026, 12, 2, 6, 20, 19, 0, time.UTC)
	for _, r := range reviewed2026Zones {
		t.Run(fmt.Sprintf("%s/%d", r.spelling, r.offset), func(t *testing.T) {
			for _, input := range []string{
				"Wed Dec  2 06:20:19 " + r.spelling + " 2026",
				"Dec 2 06:20:19 " + r.spelling + " 2026",
			} {
				parsed, err := parseDateTimeOrUnix(input, nil)
				if err != nil {
					t.Fatal(err)
				}
				name, offset := parsed.Zone()
				if name != strings.ToUpper(r.spelling) || offset != r.primary || parsed.Format("2006-01-02 15:04:05") != "2026-12-02 06:20:19" {
					t.Errorf("%q = %s, want original wall clock and %s offset %d", input, parsed, strings.ToUpper(r.spelling), r.primary)
				}
				roundTrip, err := parseDateTimeOrUnix(parsed.Format(time.UnixDate), nil)
				if err != nil || !roundTrip.Equal(parsed) {
					t.Errorf("canonical round trip %q: %s, %v", parsed.Format(time.UnixDate), roundTrip, err)
				}
			}
			source := "2026-12-02 06:20:19 " + r.spelling
			got, err := converter.ConvertTimeZone(source, "UTC")
			if err != nil {
				t.Fatal(err)
			}
			want := wall.Add(-time.Duration(r.primary) * time.Second)
			if !got.Equal(want) {
				t.Errorf("source %q = %s, want %s", source, got, want)
			}
			got, err = converter.ConvertTimeZone("2026-12-02 06:20:19 UTC", r.spelling)
			if err != nil {
				t.Fatal(err)
			}
			name, offset := got.Zone()
			if !got.Equal(wall) || name != strings.ToUpper(r.spelling) || offset != r.primary {
				t.Errorf("target %q = %s (%s, %d), want same instant, %s, %d", r.spelling, got, name, offset, strings.ToUpper(r.spelling), r.primary)
			}
		})
	}
}

func TestCompareZoneCoverage(t *testing.T) {
	reviewed := []reviewedZoneObservation{{"ABC", 3600, "Test/Known", 3600, false}}
	definitions := map[string]ZoneDefinition{"ABC": {Offset: 3600}}
	cases := []struct {
		name     string
		observed []zoneObservation
		failed   map[string]string
		want     zoneCoverageReport
	}{
		{"covered", []zoneObservation{{"ABC", 3600, "Test/Other"}}, nil, zoneCoverageReport{}},
		{"missing definition", []zoneObservation{{"ABC", 3600, "Test/Known"}, {"NEW", 7200, "Test/New"}}, nil, zoneCoverageReport{
			uncovered:  []string{`uncovered spelling "NEW" (table key NEW), observed in Test/New: add a reviewed definition`},
			unreviewed: []string{`unreviewed pair "NEW" offset +7200 seconds in Test/New: review meaning and primary offset before updating reviewed2026Zones`},
		}},
		{"unreviewed offset", []zoneObservation{{"ABC", 3600, "Test/Known"}, {"ABC", 7200, "Test/Changed"}}, nil, zoneCoverageReport{
			unreviewed: []string{`unreviewed pair "ABC" offset +7200 seconds in Test/Changed: review meaning and primary offset before updating reviewed2026Zones`},
		}},
		{"unloadable zone", []zoneObservation{{"ABC", 3600, "Test/Known"}}, map[string]string{"Test/Missing": "missing ZIP entry"}, zoneCoverageReport{
			unloadable: []string{"cannot load Test/Missing from archive: missing ZIP entry"},
		}},
		{"removed pair", nil, nil, zoneCoverageReport{
			removed: []string{`reviewed pair "ABC" offset +3600 seconds no longer observed; review without automatically removing its definition`},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := compareZoneCoverage(tc.observed, definitions, reviewed, tc.failed)
			if !slices.Equal(got.uncovered, tc.want.uncovered) || !slices.Equal(got.unreviewed, tc.want.unreviewed) || !slices.Equal(got.unloadable, tc.want.unloadable) || !slices.Equal(got.removed, tc.want.removed) {
				t.Errorf("report = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestZoneCoverageArchive uses only the explicitly supplied archive, never
// time.LoadLocation or host tzdata. Every intersecting interval is inspected.
func TestZoneCoverageArchive(t *testing.T) {
	path := os.Getenv("DTMATE_TZDATA_ARCHIVE")
	if path == "" {
		t.Skip("set DTMATE_TZDATA_ARCHIVE to a tzdata zoneinfo.zip to check archive drift")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("DTMATE_TZDATA_ARCHIVE %q: %v", path, err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	t.Logf("archive=%s SHA-256=%x window=[%s, %s) zones=%d", path, sha256.Sum256(data), start.Format(time.RFC3339), end.Format(time.RFC3339), len(ianaZoneNames))
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("DTMATE_TZDATA_ARCHIVE %q: %v", path, err)
	}
	entries := make(map[string]*zip.File)
	for _, f := range archive.File {
		entries[f.Name] = f
	}
	failed := make(map[string]string)
	var observations []zoneObservation
	numericIntervals := 0
	spellings := make(map[string]bool)
	pairs := make(map[struct {
		spelling string
		offset   int
	}]bool)
	for _, zone := range ianaZoneNames {
		entry, ok := entries[zone]
		if !ok {
			failed[zone] = "missing ZIP entry"
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			failed[zone] = err.Error()
			continue
		}
		zoneData, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readErr != nil {
			failed[zone] = readErr.Error()
			continue
		}
		if closeErr != nil {
			failed[zone] = closeErr.Error()
			continue
		}
		loc, err := time.LoadLocationFromTZData(zone, zoneData)
		if err != nil {
			failed[zone] = err.Error()
			continue
		}
		for at := start; at.Before(end); {
			current := at.In(loc)
			spelling, offset := current.Zone()
			if asciiZoneSpelling(spelling) {
				observations = append(observations, zoneObservation{spelling, offset, zone})
				spellings[spelling] = true
				pairs[struct {
					spelling string
					offset   int
				}{spelling, offset}] = true
			} else if len(spelling) > 0 && (spelling[0] == '+' || spelling[0] == '-') {
				numericIntervals++
			} else {
				t.Errorf("unexpected nonalphabetic zone name %q in %s", spelling, zone)
			}
			_, next := current.ZoneBounds()
			if next.IsZero() || !next.Before(end) {
				break
			}
			if !next.After(at) {
				t.Fatalf("non-advancing zone boundary for %s at %s: %s", zone, at, next)
			}
			at = next
		}
	}
	t.Logf("alphabetic spellings=%d pairs=%d; skipped numeric-name intervals=%d", len(spellings), len(pairs), numericIntervals)
	report := compareZoneCoverage(observations, LoadZoneDefinitions(), reviewed2026Zones, failed)
	for _, messages := range [][]string{report.uncovered, report.unreviewed, report.unloadable} {
		for _, message := range messages {
			t.Error(message)
		}
	}
	for _, message := range report.removed {
		t.Log(message)
	}
}

// asciiZoneSpelling excludes numeric tzdata names from abbreviation coverage.
func asciiZoneSpelling(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
			return false
		}
	}
	return true
}
