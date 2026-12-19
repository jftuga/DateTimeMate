// stats_test.go checks the 'stats' sub-command: reading values from stdin
// with their line numbers, and the compiled program's output, warnings, and
// errors for both arguments and stdin.
package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReadValues(t *testing.T) {
	values, lineNumbers, err := readValues(strings.NewReader("\n 23:50 \r\n\n\t\nJan 2, 2024 3:04pm"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"23:50", "Jan 2, 2024 3:04pm"}; !slices.Equal(values, want) {
		t.Errorf("values = %q, want %q", values, want)
	}
	if want := []int{2, 5}; !slices.Equal(lineNumbers, want) {
		t.Errorf("line numbers = %v, want %v", lineNumbers, want)
	}
	for _, input := range []string{"", "\n \n"} {
		if _, _, err := readValues(strings.NewReader(input)); err == nil {
			t.Errorf("readValues(%q): expected an error", input)
		}
	}
}

func TestStatsCommand(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "dtmate")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", binary, "..")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	const bedtimes = "count:    4\nearliest: 23:40:00\nlatest:   00:20:00\nrange:    40 minutes\nmean:     00:00:00\nmedian:   00:00:00\nstddev:   18 minutes 15 seconds\n"
	const spread = "warning: these times are too spread out for a meaningful mean\n"
	const est = "2026-12-02 06:20:19 EST"
	tests := []struct {
		name          string
		args          []string
		stdin         string
		aliases       string
		stdout        string
		stderr        string
		errorContains string // set when the command must fail
	}{
		{name: "arguments", args: []string{"23:50", "00:10", "23:40", "00:20"}, stdout: bedtimes},
		{name: "stdin ignores dates", args: []string{"-i"}, stdin: "2026-12-14 23:50\n2026-12-16 00:10\n\n2026-12-16 23:40\n2026-12-18 00:20\n", stdout: bedtimes},
		{name: "brief without newline", args: []string{"-b", "-n", "08:00", "08:10"}, stdout: "count:    2,earliest: 08:00:00,latest:   08:10:00,range:    10m,mean:     08:05:00,median:   08:05:00,stddev:   7m4s"},
		{name: "dates", args: []string{"--dates", "2026-12-14", "2026-12-16"}, stdout: "count:    2\nearliest: 2026-12-14 00:00:00 +0000 UTC\nlatest:   2026-12-16 00:00:00 +0000 UTC\nrange:    2 days\nmean:     2026-12-15 00:00:00 +0000 UTC\nmedian:   2026-12-15 00:00:00 +0000 UTC\nstddev:   1 day 9 hours 56 minutes 28 seconds\n"},
		{name: "spread warning", args: []string{"00:00", "12:00"}, stderr: spread, stdout: "count:    2\nearliest: 00:00:00\nlatest:   12:00:00\nrange:    12 hours\nmean:     06:00:00\nmedian:   06:00:00\nstddev:   8 hours 29 minutes 7 seconds\n"},
		{name: "no zone warning for a time of day", args: []string{est}, stdout: "count:    1\nearliest: 06:20:19\nlatest:   06:20:19\nrange:    0 seconds\nmean:     06:20:19\nmedian:   06:20:19\n"},
		{name: "one zone warning with dates", args: []string{"--dates", "-b", est, est}, stderr: cliEST, stdout: "count:    2\nearliest: 2026-12-02 06:20:19 -0500 EST\nlatest:   2026-12-02 06:20:19 -0500 EST\nrange:    0s\nmean:     2026-12-02 06:20:19 -0500 EST\nmedian:   2026-12-02 06:20:19 -0500 EST\nstddev:   0s\n"},
		{name: "alias with dates", args: []string{"--dates", "-b", "2026-12-02 08:00:00 CST", "2026-12-02 00:00:00 UTC"}, aliases: "CST=Asia/Shanghai", stdout: "count:    2\nearliest: 2026-12-02 08:00:00 +0800 CST\nlatest:   2026-12-02 00:00:00 +0000 UTC\nrange:    0s\nmean:     2026-12-02 08:00:00 +0800 CST\nmedian:   2026-12-02 08:00:00 +0800 CST\nstddev:   0s\n"},
		{name: "invalid alias", args: []string{"08:00"}, aliases: "EST=Invalid/Nowhere", errorContains: "DTMATE_TZ_ALIASES: invalid alias"},
		{name: "bad argument", args: []string{"08:00", "foo"}, errorContains: "argument 2: unable to parse date/time: \"foo\""},
		{name: "bad line after blank lines", args: []string{"-i"}, stdin: "08:00\n\n\nfoo\n", errorContains: "line 4: unable to parse date/time: \"foo\""},
		{name: "date only", args: []string{"2024-01-01"}, errorContains: "argument 1: \"2024-01-01\" has no time of day; use --dates to include dates"},
		{name: "time only with dates", args: []string{"--dates", "23:50"}, errorContains: "argument 1: \"23:50\" has no date; remove --dates to compare times of day"},
		{name: "range too long", args: []string{"--dates", "1600-01-01", "2026-01-01"}, errorContains: "292 years"},
		{name: "empty stdin", args: []string{"-i"}, errorContains: "no input on stdin"},
		{name: "no arguments", errorContains: "requires at least 1 arg"},
		{name: "stdin with arguments", args: []string{"-i", "08:00"}, errorContains: "-i/--stdin cannot be combined"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command := exec.Command(binary, append([]string{"stats"}, tt.args...)...)
			command.Env = append(os.Environ(), "TZ=UTC", "DTMATE_DATE_ORDER=", "DTMATE_TZ_ALIASES="+tt.aliases)
			command.Stdin = strings.NewReader(tt.stdin)
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			err := command.Run()
			if (err != nil) != (tt.errorContains != "") {
				t.Fatalf("err = %v; stderr = %q", err, stderr.String())
			}
			if stdout.String() != tt.stdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.stdout)
			}
			if tt.errorContains != "" {
				if !strings.Contains(stderr.String(), tt.errorContains) {
					t.Errorf("stderr = %q, missing %q", stderr.String(), tt.errorContains)
				}
				return
			}
			if stderr.String() != tt.stderr {
				t.Errorf("stderr = %q, want %q", stderr.String(), tt.stderr)
			}
		})
	}
}
