// multiple_args_test.go verifies the library operations that accept several
// values in one call: ConvertTimeZones and WarningsForZones, DurMath with
// Others, and ConvertDurations. It covers result order, agreement with the
// single-value methods, and the rule that one invalid value fails the whole
// call with an error identifying it.
package DateTimeMate

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

const multiSource = "2024-01-15 12:00:00 UTC"

func TestConvertTimeZonesOrder(t *testing.T) {
	conv := setupConverter()
	targets := []string{"America/New_York", "JST", "+05:30", "JST"}
	results, err := conv.ConvertTimeZones(multiSource, targets...)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"07:00 -0500", "21:00 +0900", "17:30 +0530", "21:00 +0900"}
	if len(results) != len(want) {
		t.Fatalf("got %d results, want %d", len(results), len(want))
	}
	for i, result := range results {
		if got := result.Format("15:04 -0700"); got != want[i] {
			t.Errorf("target %q: got %q, want %q", targets[i], got, want[i])
		}
		single, err := conv.ConvertTimeZone(multiSource, targets[i])
		if err != nil {
			t.Fatal(err)
		}
		if single.String() != result.String() {
			t.Errorf("target %q: single %v, multiple %v", targets[i], single, result)
		}
	}
}

func TestConvertTimeZonesSameInstant(t *testing.T) {
	results, err := setupConverter().ConvertTimeZones("now", ListIANAZones()...)
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range results {
		if !result.Equal(results[0]) {
			t.Fatalf("results differ: %v and %v", results[0], result)
		}
	}
}

func TestConvertTimeZonesErrors(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		targets  []string
		is       error
		contains string
	}{
		{name: "no targets", source: multiSource, is: ErrEmptyInput, contains: "no target time zones"},
		{name: "empty source", source: " ", targets: []string{"UTC", "JST"}, is: ErrEmptyInput},
		{name: "empty target", source: multiSource, targets: []string{"UTC", " "}, is: ErrEmptyInput, contains: "target time zone 2"},
		{name: "invalid source", source: "bogus", targets: []string{"UTC", "JST"}, contains: "failed to parse source time"},
		{name: "invalid first", source: multiSource, targets: []string{"Nope", "UTC", "JST"}, is: ErrInvalidTimezone, contains: `"Nope"`},
		{name: "invalid middle", source: multiSource, targets: []string{"UTC", "Nope", "JST"}, is: ErrInvalidTimezone, contains: `"Nope"`},
		{name: "invalid last", source: multiSource, targets: []string{"UTC", "JST", "Nope"}, is: ErrInvalidTimezone, contains: `"Nope"`},
		{name: "before 1970", source: "1950-01-01 12:00:00 UTC", targets: []string{"UTC", "JST"}, is: ErrPre1970},
	}
	conv := setupConverter()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results, err := conv.ConvertTimeZones(tt.source, tt.targets...)
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			if results != nil {
				t.Errorf("results=%v, want nil", results)
			}
			if tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("error %v is not %v", err, tt.is)
			}
			if !strings.Contains(err.Error(), tt.contains) {
				t.Errorf("error %q does not contain %q", err, tt.contains)
			}
			if warnings := conv.WarningsForZones(tt.source, tt.targets...); warnings != nil {
				t.Errorf("warnings=%v, want nil when conversion fails", warnings)
			}
		})
	}
}

func TestWarningsForZones(t *testing.T) {
	conv := setupConverter()
	definitions := LoadZoneDefinitions()
	est := ambiguityWarning("EST", definitions["EST"])
	ist := ambiguityWarning("IST", definitions["IST"])
	tests := []struct {
		name    string
		source  string
		targets []string
		want    []string
	}{
		{name: "targets in order then source", source: "2024-01-15 12:00:00 EST", targets: []string{"IST", "UTC"}, want: []string{ist, est}},
		{name: "distinct only", source: "2024-01-15 12:00:00 EST", targets: []string{"EST", "IST", "est"}, want: []string{est, ist}},
		{name: "time without a zone", source: "12:00", targets: []string{"UTC", "JST"}, want: []string{`"12:00" has no time zone: using local time`}},
		{name: "date/time without a zone", source: " 2024-01-15T12:00:00 ", targets: []string{"UTC", "JST"}, want: []string{`"2024-01-15T12:00:00" has no time zone: using local time`}},
		{name: "no zone with ambiguous target", source: "12:00", targets: []string{"IST", "JST"}, want: []string{ist, `"12:00" has no time zone: using local time`}},
		{name: "no zone with one target", source: "12:00", targets: []string{"UTC"}},
		{name: "relative word", source: "Now", targets: []string{"UTC", "JST"}},
		{name: "unix seconds", source: "1700265600", targets: []string{"UTC", "JST"}},
		{name: "unix milliseconds", source: "1700265600000", targets: []string{"UTC", "JST"}},
		{name: "RFC3339 Z", source: "2024-01-15T12:00:00Z", targets: []string{"UTC", "JST"}},
		{name: "numeric offset", source: "2024-01-15T12:00:00+01:00", targets: []string{"UTC", "JST"}},
		{name: "UTC offset suffix", source: "12:00 UTC+01:00", targets: []string{"UTC", "JST"}},
		{name: "IANA suffix", source: "12:00 Asia/Tokyo", targets: []string{"UTC", "JST"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := conv.WarningsForZones(tt.source, tt.targets...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConvertTimeZonesAliases(t *testing.T) {
	aliases, err := ParseZoneAliases("IST=Asia/Jerusalem")
	if err != nil {
		t.Fatal(err)
	}
	definitions := LoadZoneDefinitions()
	conv := NewTimeZoneConverter(TimeZoneConverterWithZoneAbbrevs(definitions), TimeZoneConverterWithAliases(aliases))
	const source = "2024-07-15 12:00:00 UTC"
	targets := []string{"EST", "ist"}
	results, err := conv.ConvertTimeZones(source, targets...)
	if err != nil {
		t.Fatal(err)
	}
	// the alias is DST aware, unlike the fixed definitions of IST and EST
	for i, want := range []string{"07:00 -0500 EST", "15:00 +0300 IDT"} {
		if got := results[i].Format("15:04 -0700 MST"); got != want {
			t.Errorf("target %q: got %q, want %q", targets[i], got, want)
		}
	}
	want := []string{ambiguityWarning("EST", definitions["EST"])}
	if got := conv.WarningsForZones(source, targets...); !reflect.DeepEqual(got, want) {
		t.Errorf("warnings: got %q, want %q", got, want)
	}
}

func TestDurMathOthers(t *testing.T) {
	tests := []struct {
		name     string
		operands []string
		options  []OptionsDurMath
		add, sub string
	}{
		{name: "three", operands: []string{"2h", "45m", "10m"}, add: "2 hours 55 minutes", sub: "1 hour 5 minutes"},
		{name: "mixed units", operands: []string{"1 day", "90 minutes", "1h", "30s"}, add: "1 day 2 hours 30 minutes 30 seconds", sub: "21 hours 29 minutes 30 seconds"},
		{name: "negative partway", operands: []string{"1h", "2h", "3h"}, add: "6 hours", sub: "-4 hours"},
		{name: "absolute", operands: []string{"1h", "2h", "3h"}, options: []OptionsDurMath{DurMathWithAbsolute(true)}, add: "6 hours", sub: "4 hours"},
		{name: "sub-second", operands: []string{"1s", "250ms", "250us"}, add: "1 second 250 milliseconds 250 microseconds", sub: "749 milliseconds 750 microseconds"},
		{name: "target, decimals, brief", operands: []string{"2h", "20m", "10m"}, options: []OptionsDurMath{DurMathWithTarget("hours"), DurMathWithDecimals(1), DurMathWithBrief(true)}, add: "2.5h", sub: "1.5h"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options := append([]OptionsDurMath{DurMathWithFirst(tt.operands[0]), DurMathWithSecond(tt.operands[1]), DurMathWithOthers(tt.operands[2:]...)}, tt.options...)
			dm := NewDurMath(options...)
			if got, err := dm.Add(); err != nil || got != tt.add {
				t.Errorf("Add = %q, %v; want %q", got, err, tt.add)
			}
			if got, err := dm.Sub(); err != nil || got != tt.sub {
				t.Errorf("Sub = %q, %v; want %q", got, err, tt.sub)
			}
		})
	}
}

func TestDurMathOthersErrors(t *testing.T) {
	tests := []struct {
		name     string
		operands []string
		is       error
		contains string
	}{
		{name: "invalid first", operands: []string{"x", "1h", "1h"}, contains: "first duration"},
		{name: "invalid second", operands: []string{"1h", "x", "1h"}, contains: "second duration"},
		{name: "invalid third", operands: []string{"1h", "1h", "x", "1h"}, contains: "duration 3"},
		{name: "empty fourth", operands: []string{"1h", "1h", "1h", ""}, contains: "duration 4"},
		{name: "negative second", operands: []string{"1h", "-1h", "1h"}, is: ErrNegativeDuration, contains: "second duration"},
		{name: "negative third", operands: []string{"1h", "1h", "-1h"}, is: ErrNegativeDuration, contains: "duration 3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dm := NewDurMath(DurMathWithFirst(tt.operands[0]), DurMathWithSecond(tt.operands[1]), DurMathWithOthers(tt.operands[2:]...))
			for name, operation := range map[string]func() (string, error){"Add": dm.Add, "Sub": dm.Sub} {
				got, err := operation()
				if err == nil || got != "" {
					t.Fatalf("%s = %q, %v; want an empty result and an error", name, got, err)
				}
				if tt.is != nil && !errors.Is(err, tt.is) {
					t.Errorf("%s error %v is not %v", name, err, tt.is)
				}
				if !strings.Contains(err.Error(), tt.contains) {
					t.Errorf("%s error %q does not contain %q", name, err, tt.contains)
				}
			}
		})
	}
}

func TestDurMathOthersOverflow(t *testing.T) {
	// each pair fits in the supported range; only the third operand overflows
	dm := NewDurMath(DurMathWithFirst("1 year"), DurMathWithSecond("200 years"), DurMathWithOthers("200 years"))
	if got, err := dm.Add(); !errors.Is(err, errDurationRange) {
		t.Errorf("Add = %q, %v; want a range error", got, err)
	}
	if got, err := dm.Sub(); !errors.Is(err, errDurationRange) {
		t.Errorf("Sub = %q, %v; want a range error", got, err)
	}
}

func TestDurMathString(t *testing.T) {
	dm := NewDurMath(DurMathWithFirst("1h"), DurMathWithSecond("2h"))
	if got, want := dm.String(), "First:1h Second:2h Target: Brief:false Decimals:0 Absolute:false"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	dm.Others = []string{"3h", "4h"}
	if got, want := dm.String(), "First:1h Second:2h Others:[3h 4h] Target: Brief:false Decimals:0 Absolute:false"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestConvertDurations(t *testing.T) {
	sources := []string{"90m", "2 hours", "-30m", "90m"}
	want := []string{"1h30m", "2h", "-30m", "1h30m"}
	conv := NewConv(ConvWithSource("ignored"), ConvWithTarget("hm"), ConvWithBrief(true))
	got, err := conv.ConvertDurations(sources...)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	for i, source := range sources {
		conv.Source = source
		if single, err := conv.ConvertDuration(); err != nil || single != want[i] {
			t.Errorf("single %q = %q, %v; want %q", source, single, err, want[i])
		}
	}
}

func TestConvertDurationsErrors(t *testing.T) {
	tests := []struct {
		name     string
		sources  []string
		target   string
		decimals int
		contains string
	}{
		{name: "no sources", target: "h", contains: "no source durations"},
		{name: "invalid first", sources: []string{"x", "1h", "1h"}, target: "h", contains: "source duration 1"},
		{name: "invalid middle", sources: []string{"1h", "x", "1h"}, target: "h", contains: "source duration 2"},
		{name: "out of range last", sources: []string{"1h", "1h", "300Y"}, target: "h", contains: "source duration 3"},
		{name: "invalid target", sources: []string{"1h", "2h"}, target: "bananas", contains: "invalid unit"},
		{name: "invalid decimals", sources: []string{"1h", "2h"}, target: "h", decimals: 10, contains: "decimals must be"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conv := NewConv(ConvWithTarget(tt.target), ConvWithDecimals(tt.decimals))
			got, err := conv.ConvertDurations(tt.sources...)
			if err == nil || got != nil {
				t.Fatalf("got %q, %v; want nil results and an error", got, err)
			}
			if !strings.Contains(err.Error(), tt.contains) {
				t.Errorf("error %q does not contain %q", err, tt.contains)
			}
		})
	}
	// a single source keeps its original error, without a position
	_, err := NewConv(ConvWithSource("300Y"), ConvWithTarget("h")).ConvertDuration()
	if err != errDurationRange {
		t.Errorf("single source error = %v, want %v", err, errDurationRange)
	}
}

func TestConvertTimeZonesKeepsLocations(t *testing.T) {
	// IANA targets stay DST aware rather than collapsing to a fixed offset
	results, err := setupConverter().ConvertTimeZones(multiSource, "Europe/Paris", "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	july := results[0].Add(183 * 24 * time.Hour)
	if name, _ := july.Zone(); name != "CEST" {
		t.Errorf("Paris in July = %s, want CEST", name)
	}
}

func ExampleTimeZoneConverter_ConvertTimeZones() {
	conv := NewTimeZoneConverter(TimeZoneConverterWithZoneAbbrevs(LoadZoneDefinitions()))
	results, err := conv.ConvertTimeZones("2024-01-15 12:00:00 UTC", "America/New_York", "JST")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, r := range results {
		fmt.Println(r.Format("15:04 MST"))
	}
	// Output:
	// 07:00 EST
	// 21:00 JST
}

func ExampleConv_ConvertDurations() {
	conv := NewConv(ConvWithTarget("Dhms"))
	durations, err := conv.ConvertDurations("36h", "90m")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(durations)
	// Output: [1 day 12 hours 1 hour 30 minutes]
}

func ExampleDurMathWithOthers() {
	dm := NewDurMath(DurMathWithFirst("8h"), DurMathWithSecond("45m"), DurMathWithOthers("10m", "5m"))
	difference, err := dm.Sub()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(difference)
	// Output: 7 hours
}
