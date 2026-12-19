package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const cliEST = "warning: EST is ambiguous: using Eastern Standard Time (North America) (UTC-05:00), not Australian Eastern Standard Time (UTC+10); set DTMATE_TZ_ALIASES=\"EST=<IANA zone>\" to override\n"
const cliPST = "warning: PST is ambiguous: using Pacific Standard Time (UTC-08:00), not Philippine Standard Time (UTC+8); set DTMATE_TZ_ALIASES=\"PST=<IANA zone>\" to override\n"

// TestZoneWarningCLI exercises actual process exits and separates stdout from
// stderr. A fresh binary avoids shared Cobra flags and os.Exit in the runner.
func TestZoneWarningCLI(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "dtmate")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", binary, "..")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	const est = "2026-12-02 06:20:19 EST"
	const embedded = "Wed Dec  2 06:20:19 EST 2026"
	const fmtSpec = "%Y-%m-%dT%H:%M:%S %z %Z"
	tests := []struct {
		name                                          string
		args                                          []string
		stdin, aliases, host                          string
		stdout, stderr, stdoutContains, errorContains string
	}{
		{name: "diff duplicate", args: []string{"diff", embedded, "Wed Dec  2 07:20:19 EST 2026"}, stdout: "1 hour\n", stderr: cliEST},
		{name: "diff distinct source order", args: []string{"diff", est, "2026-12-02 06:20:19 PST"}, stdout: "3 hours\n", stderr: cliEST + cliPST},
		{name: "diff two line stdin", args: []string{"diff", "--stdin"}, stdin: "Wed, 02 Dec 2026 06:20:19 EST\nWed, 02 Dec 2026 06:20:19 PST\n", stdout: "3 hours\n", stderr: cliEST + cliPST},
		{name: "diff converted", args: []string{"diff", est, "2026-12-02 07:20:19 EST", "--conv", "s"}, stdout: "3600 seconds\n", stderr: cliEST},
		{name: "diff no newline", args: []string{"diff", est, "2026-12-02 07:20:19 EST", "-n"}, stdout: "1 hour", stderr: cliEST},
		{name: "diff second fails", args: []string{"diff", est, "invalid"}, errorContains: "unable to parse"},
		{name: "diff conversion fails", args: []string{"diff", est, "2026-12-02 07:20:19 EST", "--conv", "invalid"}, errorContains: "invalid unit"},
		{name: "diff stdin second fails", args: []string{"diff", "--stdin"}, stdin: est + "\ninvalid\n", errorContains: "unable to parse"},
		{name: "dur repeated warning once", args: []string{"dur", embedded, "1h", "-a", "-r", "3"}, stdout: "2026-12-02 07:20:19 -0500 EST\n2026-12-02 08:20:19 -0500 EST\n2026-12-02 09:20:19 -0500 EST\n", stderr: cliEST},
		{name: "dur until distinct", args: []string{"dur", est, "1h", "-a", "-u", "2026-12-02 05:20:19 PST"}, stdout: "2026-12-02 07:20:19 -0500 EST\n2026-12-02 08:20:19 -0500 EST\n", stderr: cliEST + cliPST},
		{name: "dur until duplicate", args: []string{"dur", est, "1h", "-a", "-u", "2026-12-02 08:20:19 EST"}, stdout: "2026-12-02 07:20:19 -0500 EST\n2026-12-02 08:20:19 -0500 EST\n", stderr: cliEST},
		{name: "dur no newline", args: []string{"dur", est, "1h", "-a", "-r", "2", "-n"}, stdout: "2026-12-02 07:20:19 -0500 EST,2026-12-02 08:20:19 -0500 EST", stderr: cliEST},
		{name: "dur subtract", args: []string{"dur", est, "1h", "-s"}, stdout: "2026-12-02 05:20:19 -0500 EST\n", stderr: cliEST},
		{name: "dur amount fails", args: []string{"dur", est, "invalid", "-a"}, errorContains: "Invalid period"},
		{name: "dur until fails", args: []string{"dur", est, "1h", "-a", "-u", "invalid"}, errorContains: "unable to parse"},
		{name: "dur until direction fails", args: []string{"dur", est, "1h", "-a", "-u", "2026-12-01 06:20:19 PST"}, errorContains: "not after"},
		{name: "dur range fails", args: []string{"dur", est, "3000000h", "-a", "-r", "2"}, errorContains: "exceeds the supported range"},
		{name: "dur formatting fails after iterations", args: []string{"dur", est, "1h", "-a", "-r", "3", "-f", "%Q"}, errorContains: "failed to compile format"},
		{name: "fmt embedded", args: []string{"fmt", embedded, fmtSpec}, stdout: "2026-12-02T06:20:19 -0500 EST\n", stderr: cliEST},
		{name: "fmt fallback", args: []string{"fmt", "Dec 2 06:20:19 EST 2026", fmtSpec}, stdout: "2026-12-02T06:20:19 -0500 EST\n", stderr: cliEST},
		{name: "fmt agreeing numeric", args: []string{"fmt", "2026-12-02 06:20:19 -0500 EST", fmtSpec}, stdout: "2026-12-02T06:20:19 -0500 EST\n", stderr: cliEST},
		{name: "fmt no newline", args: []string{"fmt", est, fmtSpec, "-n"}, stdout: "2026-12-02T06:20:19 -0500 EST", stderr: cliEST},
		{name: "fmt formatting fails", args: []string{"fmt", est, "%Q"}, errorContains: "failed to compile format"},
		{name: "fmt contradiction", args: []string{"fmt", "2026-12-02 06:20:19 +0100 EST", fmtSpec}, errorContains: "source names both"},
		{name: "help alias scope", args: []string{"--help-all"}, stdoutContains: "DTMATE_TZ_ALIASES maps abbreviations to IANA zones for diff, dur, fmt, stats, and tz"},
		{name: "list zone alias scope", args: []string{"tz", "--list-zones"}, stdoutContains: "for diff, dur, fmt, stats, and tz"},
		{name: "version", args: []string{"--version"}, stdout: "dtmate version 1.27.0\nhttps://github.com/jftuga/DateTimeMate\n"},
		{name: "fmt list", args: []string{"fmt", "--list"}, stdoutContains: "%Z  the time zone name"},
		{name: "fmt alias", args: []string{"fmt", "2026-12-02 06:20:19 CST", fmtSpec}, aliases: "CST=Asia/Shanghai", stdout: "2026-12-02T06:20:19 +0800 CST\n"},
		{name: "fmt alias follows DST", args: []string{"fmt", "2026-07-04 12:00:00 EST", fmtSpec}, aliases: "EST=America/New_York", stdout: "2026-07-04T12:00:00 -0400 EDT\n"},
		{name: "fmt invalid alias", args: []string{"fmt", "2026-12-02 06:20:19", fmtSpec}, aliases: "CST=Invalid/Nowhere", errorContains: "DTMATE_TZ_ALIASES: invalid alias"},
		{name: "diff alias", args: []string{"diff", "Thu Dec  3 07:47:42 EST 2026", "Thu Dec  3 07:46:19 EST 2026"}, aliases: "EST=America/New_York", stdout: "-1 minute 23 seconds\n"},
		{name: "diff alias changes result", args: []string{"diff", "2026-12-02 06:20:19 CST", "2026-12-02 06:20:19 UTC"}, aliases: "CST=Asia/Shanghai", stdout: "8 hours\n"},
		{name: "diff alias leaves other warnings", args: []string{"diff", est, "2026-12-02 06:20:19 PST"}, aliases: "EST=America/New_York", stdout: "3 hours\n", stderr: cliPST},
		{name: "diff stdin alias", args: []string{"diff", "--stdin"}, stdin: est + "\n2026-12-02 07:20:19 EST\n", aliases: "EST=America/New_York", stdout: "1 hour\n"},
		{name: "diff invalid alias", args: []string{"diff", "2026-12-02", "2026-12-03"}, aliases: "EST", errorContains: "DTMATE_TZ_ALIASES: invalid alias"},
		{name: "dur alias from and until", args: []string{"dur", "2026-03-08 01:30:00 EST", "1h", "-a", "-u", "2026-03-08 03:30:00 EST"}, aliases: "EST=America/New_York", stdout: "2026-03-08 03:30:00 -0400 EDT\n"},
		{name: "dur invalid alias", args: []string{"dur", "2026-12-02", "1h", "-a"}, aliases: "EST=Invalid/Nowhere", errorContains: "DTMATE_TZ_ALIASES: invalid alias"},
		{name: "fmt slash warning once", args: []string{"fmt", "01/02/2026 06:20:19", "%F"}, stdout: "2026-01-02\n", stderr: "warning: \"01/02/2026 06:20:19\" is ambiguous: interpreting as month/day/year; set DTMATE_DATE_ORDER=DMY to override\n"},
		{name: "fmt numeric no inferred warning", args: []string{"fmt", "2026-12-02T06:20:19-05:00", "%F %T %z"}, host: "America/New_York", stdout: "2026-12-02 06:20:19 -0500\n"},
		{name: "fmt local EST no inferred warning", args: []string{"fmt", "2026-12-02 06:20:19", fmtSpec}, host: "America/New_York", stdout: "2026-12-02T06:20:19 -0500 EST\n"},
		{name: "tz embedded", args: []string{"tz", embedded, "UTC"}, stdout: "2026-12-02 11:20:19 +0000 UTC\n", stderr: cliEST},
		{name: "tz RFC1123", args: []string{"tz", "Wed, 02 Dec 2026 06:20:19 EST", "UTC"}, stdout: "2026-12-02 11:20:19 +0000 UTC\n", stderr: cliEST},
		{name: "tz target first", args: []string{"tz", embedded, "PST"}, stdout: "2026-12-02 03:20:19 -0800 PST\n", stderr: cliPST + cliEST},
		{name: "tz duplicate", args: []string{"tz", embedded, "EST"}, stdout: "2026-12-02 06:20:19 -0500 EST\n", stderr: cliEST},
		{name: "tz no newline", args: []string{"tz", embedded, "UTC", "-n"}, stdout: "2026-12-02 11:20:19 +0000 UTC", stderr: cliEST},
		{name: "tz IANA no inferred warning", args: []string{"tz", "2026-12-02 06:20:19 America/New_York", "America/New_York"}, stdout: "2026-12-02 06:20:19 -0500 EST\n"},
		{name: "tz embedded alias", args: []string{"tz", "Wed Dec  2 06:20:19 CST 2026", "UTC"}, aliases: "CST=Asia/Shanghai", stdout: "2026-12-01 22:20:19 +0000 UTC\n"},
		{name: "tz invalid alias", args: []string{"tz", embedded, "CST"}, aliases: "CST=Invalid/Nowhere", errorContains: "invalid alias"},
		{name: "tz invalid source", args: []string{"tz", "invalid", "EST"}, errorContains: "unable to parse"},
		{name: "tz invalid target", args: []string{"tz", est, "Invalid/Nowhere"}, errorContains: "failed to resolve target"},
		{name: "tz formatting fails", args: []string{"tz", est, "PST", "--format", "%Q"}, errorContains: "failed to compile format"},
		{name: "tz pre1970 fails", args: []string{"tz", "1950-01-01 06:20:19 EST", "PST"}, errorContains: "before 1970"},
		{name: "tz slash warning once", args: []string{"tz", "01/02/2026 06:20:19 EST", "UTC"}, stdout: "2026-01-02 11:20:19 +0000 UTC\n", stderr: "warning: \"01/02/2026 06:20:19\" is ambiguous: interpreting as month/day/year; set DTMATE_DATE_ORDER=DMY to override\n" + cliEST},
		{name: "tz several targets", args: []string{"tz", "2026-12-02 06:20:19 UTC", "America/New_York", "JST", "Europe/Paris"}, stdout: "2026-12-02 01:20:19 -0500 EST\n2026-12-02 15:20:19 +0900 JST\n2026-12-02 07:20:19 +0100 CET\n"},
		{name: "tz several targets no newline", args: []string{"tz", "2026-12-02 06:20:19 UTC", "UTC", "JST", "-n", "--format", "%H:%M"}, stdout: "06:20,15:20"},
		{name: "tz several targets warn once", args: []string{"tz", est, "PST", "EST", "PST"}, stdout: "2026-12-02 03:20:19 -0800 PST\n2026-12-02 06:20:19 -0500 EST\n2026-12-02 03:20:19 -0800 PST\n", stderr: cliPST + cliEST},
		{name: "tz several targets alias", args: []string{"tz", "2024-07-15 12:00:00 UTC", "IST", "EST"}, aliases: "IST=Asia/Jerusalem", stdout: "2024-07-15 15:00:00 +0300 IDT\n2024-07-15 07:00:00 -0500 EST\n", stderr: cliEST},
		{name: "tz several targets invalid alias", args: []string{"tz", "2024-07-15 12:00:00 UTC", "UTC", "JST"}, aliases: "IST=Invalid/Nowhere", errorContains: "DTMATE_TZ_ALIASES: invalid alias"},
		{name: "tz several targets bad target", args: []string{"tz", est, "UTC", "Invalid/Nowhere", "PST"}, errorContains: "failed to resolve target timezone \"Invalid/Nowhere\""},
		{name: "tz several targets formatting fails", args: []string{"tz", est, "UTC", "PST", "--format", "%Q"}, errorContains: "failed to compile format"},
		{name: "tz several targets negative offset", args: []string{"tz", "--", "2026-12-02 06:20:19 UTC", "JST", "-05:00"}, stdout: "2026-12-02 15:20:19 +0900 JST\n2026-12-02 01:20:19 -0500 UTC-05:00\n"},
		{name: "tz several targets source without zone", args: []string{"tz", "2026-12-02T06:20:19", "UTC", "JST"}, host: "America/New_York", stdout: "2026-12-02 11:20:19 +0000 UTC\n2026-12-02 20:20:19 +0900 JST\n", stderr: "warning: \"2026-12-02T06:20:19\" has no time zone: using local time\n"},
		{name: "tz one target source without zone", args: []string{"tz", "2026-12-02T06:20:19", "JST"}, stdout: "2026-12-02 15:20:19 +0900 JST\n"},
		{name: "tz no target", args: []string{"tz", est}, errorContains: "requires at least 2 arg(s), only received 1"},
		{name: "durmath several add", args: []string{"durmath", "1h30m", "45m", "10m", "-a"}, stdout: "2 hours 25 minutes\n"},
		{name: "durmath several subtract", args: []string{"durmath", "8h", "45m", "10m", "-s", "-b", "-n"}, stdout: "7h5m"},
		{name: "durmath several bad operand", args: []string{"durmath", "8h", "45m", "10x", "-a"}, errorContains: "duration 3: invalid source duration"},
		{name: "durmath several negative operand", args: []string{"durmath", "8h", "45m", "1 year -3 days", "-a"}, errorContains: "duration 3: durmath does not accept negative durations"},
		{name: "durmath one operand", args: []string{"durmath", "8h", "-a"}, errorContains: "requires at least 2 arg(s), only received 1"},
		{name: "conv several sources", args: []string{"conv", "90m", "2h", "-30m", "hm"}, stdout: "1 hour 30 minutes\n2 hours\n-30 minutes\n"},
		{name: "conv unquoted duration is two sources", args: []string{"conv", "1h", "30m", "m"}, stdout: "60 minutes\n30 minutes\n"},
		{name: "conv several sources flags", args: []string{"conv", "-bn", "-d", "1", "90m", "2h", "h"}, stdout: "1.5h,2.0h"},
		{name: "conv several sources target warns once", args: []string{"conv", "90s", "2m", "ms"}, stdout: "1 minute 30 seconds\n2 minutes\n", stderr: "warning: target \"ms\" is ambiguous: interpreting as minutes+seconds; use \".ms\" or \"milliseconds\" for milliseconds\n"},
		{name: "conv several bad source", args: []string{"conv", "90m", "2x", "30m", "m"}, errorContains: "source duration 2: invalid source duration"},
		{name: "conv no target", args: []string{"conv", "90m"}, errorContains: "requires at least 2 arg(s), only received 1"},
		{name: "dur add false", args: []string{"dur", "2024-01-01", "1h", "--add=false"}, errorContains: "no operation selected"},
		{name: "dur sub false", args: []string{"dur", "2024-01-01", "1h", "--sub=false"}, errorContains: "no operation selected"},
		{name: "dur add true", args: []string{"dur", "2024-01-01", "1h", "--add=true"}, stdout: "2024-01-01 01:00:00 +0000 UTC\n"},
		{name: "durmath add false", args: []string{"durmath", "2h", "30m", "--add=false"}, errorContains: "no operation selected"},
		{name: "durmath sub false", args: []string{"durmath", "2h", "30m", "--sub=false"}, errorContains: "no operation selected"},
		{name: "durmath sub true", args: []string{"durmath", "2h", "30m", "--sub=true"}, stdout: "1 hour 30 minutes\n"},
		{name: "dur days over skipped midnight", args: []string{"dur", "2024-09-06", "1D", "-a", "-r", "3", "-f", "%F %T"}, host: "America/Santiago", stdout: "2024-09-07 00:00:00\n2024-09-08 01:00:00\n2024-09-09 00:00:00\n"},
		{name: "dur days back over skipped midnight", args: []string{"dur", "2024-09-10", "1D", "-s", "-u", "2024-09-07", "-f", "%F %T"}, host: "America/Santiago", stdout: "2024-09-09 00:00:00\n2024-09-08 01:00:00\n2024-09-07 00:00:00\n"},
		{name: "dur day onto skipped time", args: []string{"dur", "2024-03-09 02:30:00", "1D", "-a", "-r", "2", "-f", "%F %T"}, host: "America/New_York", stdout: "2024-03-10 03:00:00\n2024-03-11 02:30:00\n"},
		{name: "dur whole amount with a decimal point", args: []string{"dur", "2024-03-09 02:30:00", "1.0D", "-a", "-r", "2", "-f", "%F %T"}, host: "America/New_York", stdout: "2024-03-10 03:00:00\n2024-03-11 02:30:00\n"},
		{name: "dur fractional days over skipped time", args: []string{"dur", "2024-03-09 02:30:00", "1.5D", "-a", "-f", "%F %T"}, host: "America/New_York", stdout: "2024-03-10 15:00:00\n"},
		{name: "dur week and day until over skipped time", args: []string{"dur", "2024-03-02 02:30:00", "1W1D", "-a", "-u", "2024-03-19", "-f", "%F %T"}, host: "America/New_York", stdout: "2024-03-10 03:00:00\n2024-03-18 02:30:00\n"},
		{name: "dur days over a skipped date", args: []string{"dur", "2011-12-28", "1D", "-a", "-u", "2012-01-01", "-f", "%F %T"}, host: "Pacific/Apia", stdout: "2011-12-29 00:00:00\n2011-12-31 00:00:00\n2011-12-31 00:00:00\n2012-01-01 00:00:00\n"},
		{name: "dur day and hours over skipped time", args: []string{"dur", "2024-03-09 02:30:00", "1D1h", "-a", "-f", "%F %T"}, host: "America/New_York", stdout: "2024-03-10 04:00:00\n"},
		{name: "dur years from leap day", args: []string{"dur", "2024-02-29", "1Y", "-a", "-r", "4", "-f", "%F"}, stdout: "2025-03-01\n2026-03-01\n2027-03-01\n2028-03-01\n"},
		{name: "dur zero days until", args: []string{"dur", "2024-01-01", "0D", "-a", "-u", "2024-01-02"}, errorContains: "does not advance"},
		{name: "conv double minus", args: []string{"conv", "--", "--1h30m", "m"}, errorContains: "more than one leading minus sign"},
		{name: "conv spaced double minus", args: []string{"conv", "--", "- -1h30m", "m"}, errorContains: "more than one leading minus sign"},
		{name: "conv negative amount after a leading minus", args: []string{"conv", "-1 hour -30 minutes", "m"}, stdout: "-30 minutes\n"},
		{name: "conv spaces around negative", args: []string{"conv", " -1h30m ", "\t-1 hour 30 minutes", "m"}, stdout: "-90 minutes\n-90 minutes\n"},
		{name: "fmt skipped time", args: []string{"fmt", "2024-03-10 02:30:00", "%F %T"}, host: "America/New_York", errorContains: "a clock change skips this time: 2024-03-10 02:30:00 does not exist in the local time zone"},
		{name: "fmt same time on another day", args: []string{"fmt", "03/13/2024 02:30", "%F %T"}, host: "America/New_York", stdout: "2024-03-13 02:30:00\n"},
		{name: "fmt skipped compact time", args: []string{"fmt", "20240310023000", "%F %T"}, host: "America/New_York", errorContains: "a clock change skips this time"},
		{name: "fmt date with skipped midnight", args: []string{"fmt", "2024-09-08", "%F %T %z"}, host: "America/Santiago", stdout: "2024-09-08 01:00:00 -0300\n"},
		{name: "fmt month date with skipped midnight", args: []string{"fmt", "Sep 8, 2024", "%F %T %z"}, host: "America/Santiago", stdout: "2024-09-08 01:00:00 -0300\n"},
		{name: "fmt skipped date", args: []string{"fmt", "2011-12-30", "%F"}, host: "Pacific/Apia", errorContains: "a clock change skips this time: 2011-12-30 does not exist"},
		{name: "fmt date with two midnights", args: []string{"fmt", "2016-10-29", "%F %T %z"}, host: "Asia/Gaza", stdout: "2016-10-29 00:00:00 +0300\n"},
		{name: "fmt skipped time with offset", args: []string{"fmt", "2024-03-10T02:30:00Z", "%F %T"}, host: "America/New_York", stdout: "2024-03-10 02:30:00\n"},
		{name: "fmt skipped alias time", args: []string{"fmt", "2024-03-10 02:30:00 EST", "%F %T"}, aliases: "EST=America/New_York", errorContains: "does not exist in America/New_York"},
		{name: "diff skipped time", args: []string{"diff", "2024-03-10 01:30:00", "2024-03-10 02:30:00"}, host: "America/New_York", errorContains: "a clock change skips this time"},
		{name: "dur skipped time", args: []string{"dur", "2024-03-10 02:30:00", "1h", "-a"}, host: "America/New_York", errorContains: "a clock change skips this time"},
		{name: "tz skipped time", args: []string{"tz", "2024-03-10 02:30:00 America/New_York", "America/New_York"}, errorContains: "does not exist in America/New_York"},
		{name: "tz skipped slash time", args: []string{"tz", "3/10/24 2:30 AM America/New_York", "UTC"}, errorContains: "a clock change skips this time"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			command := exec.Command(binary, tc.args...)
			for _, entry := range os.Environ() {
				if strings.HasPrefix(entry, "TZ=") || strings.HasPrefix(entry, "DTMATE_TZ_ALIASES=") || strings.HasPrefix(entry, "DTMATE_DATE_ORDER=") {
					continue
				}
				command.Env = append(command.Env, entry)
			}
			host := tc.host
			if host == "" {
				host = "UTC"
			}
			command.Env = append(command.Env, "TZ="+host, "DTMATE_TZ_ALIASES="+tc.aliases)
			command.Stdin = strings.NewReader(tc.stdin)
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			err := command.Run()
			if tc.errorContains != "" {
				exit, ok := err.(*exec.ExitError)
				if !ok || exit.ExitCode() != 1 {
					t.Errorf("exit=%v, want status 1", err)
				}
				if stdout.Len() != 0 {
					t.Errorf("failure stdout=%q", stdout.String())
				}
				if !strings.Contains(stderr.String(), tc.errorContains) || strings.Contains(stderr.String(), "is ambiguous: using") {
					t.Errorf("failure stderr=%q, want %q and no zone warning", stderr.String(), tc.errorContains)
				}
				return
			}
			if err != nil {
				t.Fatalf("exit=%v; stderr=%q", err, stderr.String())
			}
			if tc.stdoutContains != "" {
				if !strings.Contains(stdout.String(), tc.stdoutContains) {
					t.Errorf("stdout=%q, missing %q", stdout.String(), tc.stdoutContains)
				}
			} else if stdout.String() != tc.stdout {
				t.Errorf("stdout=%q, want %q", stdout.String(), tc.stdout)
			}
			if stderr.String() != tc.stderr {
				t.Errorf("stderr=%q, want %q", stderr.String(), tc.stderr)
			}
		})
	}
}
