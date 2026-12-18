// tz_test.go verifies the CLI layer of the 'tz' sub-command: rendering of
// results in the default layout and with --format, the converter built from
// the DTMATE_TZ_ALIASES environment variable and --force, argument
// validation for the list flags, and the flag-error hint that explains why a
// negative UTC offset target such as -05:00 is read as a flag. Every source
// either carries its own zone or offset, or is compared by time of day only,
// so results do not depend on the local time zone or the current date.
package cmd

import (
	"errors"
	"strings"
	"testing"

	"github.com/jftuga/DateTimeMate"
)

// newTestTzConverter builds the CLI converter with no aliases and the
// given --force setting, restoring the flag when the test ends
func newTestTzConverter(t *testing.T, force bool) *DateTimeMate.TimeZoneConverter {
	t.Helper()
	t.Setenv(DateTimeMate.ZoneAliasesEnvVar, "")
	saved := optTzForce
	optTzForce = force
	t.Cleanup(func() { optTzForce = saved })
	return newTimeZoneConverter()
}

// tzResult renders the conversion of source to a single target
func tzResult(tz *DateTimeMate.TimeZoneConverter, source, target, format string) (string, error) {
	results, err := tzResults(tz, source, []string{target}, format)
	if err != nil {
		return "", err
	}
	return results[0], nil
}

func TestTzResult(t *testing.T) {
	tz := newTestTzConverter(t, false)
	tests := []struct {
		name   string
		source string
		target string
		format string
		want   string
	}{
		{name: "IANA target", source: "2024-01-15 12:00:00 UTC", target: "America/New_York", want: "2024-01-15 07:00:00 -0500 EST"},
		{name: "abbreviation target", source: "2024-01-15 12:00:00 UTC", target: "JST", want: "2024-01-15 21:00:00 +0900 JST"},
		{name: "seconds target", source: "2024-01-15 12:00:00 UTC", target: "19800", want: "2024-01-15 17:30:00 +0530 UTC+05:30"},
		{name: "UTC+HH:MM source", source: "2024-01-15 09:25 UTC+01:00", target: "UTC", want: "2024-01-15 08:25:00 +0000 UTC"},
		{name: "UTC-HH:MM source", source: "2024-01-15 12:34 UTC-05:00", target: "UTC", want: "2024-01-15 17:34:00 +0000 UTC"},
		{name: "UTC+H source", source: "2024-01-15 09:25 UTC+1", target: "UTC", want: "2024-01-15 08:25:00 +0000 UTC"},
		{name: "HH:MM:SS with offset source", source: "2024-01-15 09:25:30 +05:30", target: "UTC", want: "2024-01-15 03:55:30 +0000 UTC"},
		{name: "+HH:MM target", source: "2024-01-15 12:00:00 UTC", target: "+05:30", want: "2024-01-15 17:30:00 +0530 UTC+05:30"},
		{name: "UTC+H:MM source", source: "2024-01-15 17:30 UTC+5:30", target: "UTC", want: "2024-01-15 12:00:00 +0000 UTC"},
		{name: "UTC+H:MM target", source: "2024-01-15 12:00:00 UTC", target: "UTC+5:30", want: "2024-01-15 17:30:00 +0530 UTC+05:30"},
		{name: "UTC+H target", source: "2024-01-15 12:00:00 UTC", target: "UTC+1", want: "2024-01-15 13:00:00 +0100 UTC+01:00"},
		{name: "UTC-HH:MM target", source: "2024-01-15 12:00:00 UTC", target: "UTC-09:30", want: "2024-01-15 02:30:00 -0930 UTC-09:30"},
		{name: "strftime format", source: "2024-01-15 12:00:00 UTC", target: "America/New_York", format: "%Y-%m-%d %I:%M %p %Z", want: "2024-01-15 07:00 AM EST"},
		{name: "strftime format offset target", source: "2024-01-15 12:00:00 UTC", target: "UTC+05:30", format: "%H:%M %z", want: "17:30 +0530"},
		{name: "bare HH:MM with offset", source: "09:25 UTC+01:00", target: "UTC", format: "%H:%M:%S", want: "08:25:00"},
		{name: "bare HH:MM:SS with offset", source: "12:34:56 UTC-05:00", target: "UTC", format: "%H:%M:%S", want: "17:34:56"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tzResult(tz, tt.source, tt.target, tt.format)
			if err != nil {
				t.Fatalf("tzResult(%q, %q, %q) unexpected error: %v", tt.source, tt.target, tt.format, err)
			}
			if got != tt.want {
				t.Errorf("tzResult(%q, %q, %q) = %q, want %q", tt.source, tt.target, tt.format, got, tt.want)
			}
		})
	}
}

func TestTzResultRoundTrip(t *testing.T) {
	tz := newTestTzConverter(t, false)

	// the default output re-parses as a source, including offset targets
	// whose zone is named in the UTC±HH:MM form
	for _, target := range []string{"UTC+05:30", "UTC-09:30", "19800", "Asia/Kathmandu", "America/New_York"} {
		out, err := tzResult(tz, "2024-01-15 12:00:00 UTC", target, "")
		if err != nil {
			t.Fatalf("convert to %s: %v", target, err)
		}
		back, err := tzResult(tz, out, "UTC", "")
		if err != nil {
			t.Fatalf("re-parse %q: %v", out, err)
		}
		if back != "2024-01-15 12:00:00 +0000 UTC" {
			t.Errorf("round trip via %s (%q): got %q", target, out, back)
		}
	}
}

func TestTzResultErrors(t *testing.T) {
	tz := newTestTzConverter(t, false)
	tests := []struct {
		name     string
		source   string
		target   string
		contains string
	}{
		{name: "malformed offset source", source: "2024-01-15 09:25 +5:30", target: "UTC", contains: `invalid UTC offset "+5:30"`},
		{name: "out of range offset target", source: "2024-01-15 12:00:00 UTC", target: "+14:30", contains: "out of valid range"},
		{name: "GMT offset target", source: "2024-01-15 12:00:00 UTC", target: "GMT+1", contains: "invalid timezone specification"},
		{name: "unknown zone", source: "2024-01-15 12:00:00 UTC", target: "Not/AZone", contains: "invalid timezone specification"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tzResult(tz, tt.source, tt.target, "")
			if err == nil {
				t.Fatalf("tzResult(%q, %q) expected an error, got none", tt.source, tt.target)
			}
			if !strings.Contains(err.Error(), tt.contains) {
				t.Errorf("tzResult(%q, %q) error %q does not contain %q", tt.source, tt.target, err, tt.contains)
			}
		})
	}
}

func TestTzForce(t *testing.T) {
	const source = "1950-06-01 12:00:00 UTC"

	// without --force a pre-1970 source is rejected with ErrPre1970, which
	// outputTzConversion uses to suggest the flag
	_, err := tzResult(newTestTzConverter(t, false), source, "UTC+01:00", "")
	if !errors.Is(err, DateTimeMate.ErrPre1970) {
		t.Fatalf("without --force: got %v, want ErrPre1970", err)
	}

	got, err := tzResult(newTestTzConverter(t, true), source, "UTC+01:00", "")
	if err != nil {
		t.Fatalf("with --force: unexpected error: %v", err)
	}
	if want := "1950-06-01 13:00:00 +0100 UTC+01:00"; got != want {
		t.Errorf("with --force: got %q, want %q", got, want)
	}
}

func TestTzAliasesFromEnv(t *testing.T) {
	t.Setenv(DateTimeMate.ZoneAliasesEnvVar, "IST=Asia/Jerusalem")
	tz := newTimeZoneConverter()

	// the alias pins IST to Jerusalem, which observes IDT in July
	got, err := tzResult(tz, "2024-07-15 12:00:00 UTC", "IST", "")
	if err != nil {
		t.Fatalf("aliased IST: unexpected error: %v", err)
	}
	if want := "2024-07-15 15:00:00 +0300 IDT"; got != want {
		t.Errorf("aliased IST: got %q, want %q", got, want)
	}
	if warnings := tz.Warnings("2024-07-15 12:00:00 UTC", "IST"); len(warnings) != 0 {
		t.Errorf("aliased IST: expected no warnings, got %v", warnings)
	}
}

func TestTzArgs(t *testing.T) {
	tests := []struct {
		name      string
		listZones bool
		listIANA  bool
		args      []string
		wantErr   bool
	}{
		{name: "source and target", args: []string{"12:00 UTC", "EST"}},
		{name: "missing target", args: []string{"12:00 UTC"}, wantErr: true},
		{name: "several targets", args: []string{"12:00 UTC", "JST", "EST"}},
		{name: "list zones", listZones: true},
		{name: "list zones with args", listZones: true, args: []string{"12:00 UTC", "EST"}, wantErr: true},
		{name: "list iana", listIANA: true},
		{name: "list iana with args", listIANA: true, args: []string{"12:00 UTC"}, wantErr: true},
	}

	savedZones, savedIANA := optTzListZones, optTzListIANA
	t.Cleanup(func() { optTzListZones, optTzListIANA = savedZones, savedIANA })
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			optTzListZones, optTzListIANA = tt.listZones, tt.listIANA
			err := tzCmd.Args(tzCmd, tt.args)
			if tt.wantErr && err == nil {
				t.Fatalf("args %q: expected an error, got none", tt.args)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("args %q: unexpected error: %v", tt.args, err)
			}
		})
	}
}

func TestNegativeOffsetHint(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		rewrite bool
	}{
		{name: "negative HH:MM offset", err: errors.New("unknown shorthand flag: '0' in -05:00"), rewrite: true},
		{name: "negative HH offset", err: errors.New("unknown shorthand flag: '1' in -12"), rewrite: true},
		{name: "negative seconds offset", err: errors.New("unknown shorthand flag: '3' in -34200"), rewrite: true},
		{name: "unknown letter flag", err: errors.New("unknown shorthand flag: 'x' in -x"), rewrite: false},
		{name: "unrelated error", err: errors.New("some other error"), rewrite: false},
		{name: "truncated marker", err: errors.New("unknown shorthand flag: '"), rewrite: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := negativeOffsetHint(nil, tt.err)
			if !tt.rewrite {
				if got != tt.err {
					t.Fatalf("expected error to pass through unchanged, got: %v", got)
				}
				return
			}
			if got == tt.err {
				t.Fatal("expected error to be rewritten, got the original")
			}
			if !strings.Contains(got.Error(), "UTC-05:00") {
				t.Errorf("rewritten error %q does not suggest UTC-05:00", got.Error())
			}
		})
	}
}

func TestNegativeOffsetHintRegistered(t *testing.T) {
	// parse a real negative offset target through the tz command's flag
	// set so the pflag message and the registered hint are both exercised
	parseErr := tzCmd.ParseFlags([]string{"12:00 UTC", "-05:00"})
	if parseErr == nil {
		t.Fatal("expected -05:00 to be rejected as a flag, got no error")
	}
	got := tzCmd.FlagErrorFunc()(tzCmd, parseErr)
	if !strings.Contains(got.Error(), "UTC-05:00") {
		t.Errorf("registered flag error func returned %q, want the negative offset hint", got.Error())
	}
}
