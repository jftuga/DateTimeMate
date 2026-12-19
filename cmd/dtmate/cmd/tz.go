package cmd

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/jftuga/DateTimeMate"
	"github.com/spf13/cobra"
)

var optTzListZones bool
var optTzListIANA bool
var optTzForce bool
var optTzFormat string

var tzCmd = &cobra.Command{
	Use:   "tz [date/time] [target time zone]...",
	Short: "Convert a date/time from one time zone to one or more others",
	Example: `  dtmate tz "2024-01-15 12:00:00 UTC" America/New_York
  dtmate tz "2024-01-15 12:00:00 UTC" America/New_York JST Europe/Paris`,
	Args: func(cmd *cobra.Command, args []string) error {
		if optTzListZones || optTzListIANA {
			return cobra.NoArgs(cmd, args)
		}
		return cobra.MinimumNArgs(2)(cmd, args)
	},
	Run: func(cmd *cobra.Command, args []string) {
		if optTzListZones {
			listZones()
			return
		}
		if optTzListIANA {
			listIANAZones()
			return
		}
		outputTzConversions(args[0], args[1:])
	},
}

func init() {
	rootCmd.AddCommand(tzCmd)
	tzCmd.Flags().BoolVarP(&optTzListZones, "list-zones", "l", false, "list the supported time zone abbreviations and exit")
	tzCmd.Flags().BoolVarP(&optTzListIANA, "list-iana", "I", false, "list the IANA time zone names (e.g. America/New_York) and exit")
	tzCmd.Flags().BoolVarP(&optTzForce, "force", "f", false, "convert date/times before 1970 despite unreliable time zone data")
	tzCmd.Flags().StringVar(&optTzFormat, "format", "", "output results with strftime formatting")
	tzCmd.MarkFlagsMutuallyExclusive("list-zones", "list-iana")
	tzCmd.SetFlagErrorFunc(negativeOffsetHint)
}

// negativeOffsetHint rewrites the cryptic pflag error produced when a
// negative UTC offset target such as -05:00 is parsed as shorthand flags;
// any other flag error is returned unchanged
func negativeOffsetHint(cmd *cobra.Command, err error) error {
	if isNegativeNumberFlagError(err) {
		return fmt.Errorf("a negative UTC offset is read as a flag; write it as UTC-05:00, or put -- before the arguments, e.g.:\n  dtmate tz \"12:00 UTC\" UTC-05:00\n  dtmate tz -- \"12:00 UTC\" -05:00\n")
	}
	return err
}

func newTimeZoneConverter() *DateTimeMate.TimeZoneConverter {
	return DateTimeMate.NewTimeZoneConverter(
		DateTimeMate.TimeZoneConverterWithZoneAbbrevs(DateTimeMate.LoadZoneDefinitions()),
		DateTimeMate.TimeZoneConverterWithAliases(zoneAliasesFromEnv()),
		DateTimeMate.TimeZoneConverterWithAllowPre1970(optTzForce))
}

// tzOutputLayout is the default rendering of a tz result; it re-parses as
// a tz source, so output can be fed back in
const tzOutputLayout = "2006-01-02 15:04:05 -0700 MST"

// tzResults converts source to each target and renders the results in
// tzOutputLayout, or with the strftime format when one is given
func tzResults(tz *DateTimeMate.TimeZoneConverter, source string, targets []string, format string) ([]string, error) {
	converted, err := tz.ConvertTimeZones(source, targets...)
	if err != nil {
		return nil, err
	}
	results := make([]string, len(converted))
	for i, t := range converted {
		if format == "" {
			results[i] = t.Format(tzOutputLayout)
			continue
		}
		results[i], err = DateTimeMate.FormatTime(t, format)
		if err != nil {
			return nil, err
		}
	}
	return results, nil
}

// outputTzConversions prints source in each target time zone, in order; any
// invalid target fails the command
func outputTzConversions(source string, targets []string) {
	tz := newTimeZoneConverter()
	results, err := tzResults(tz, source, targets, optTzFormat)
	if err != nil {
		if errors.Is(err, DateTimeMate.ErrPre1970) {
			fmt.Fprintln(os.Stderr, err, "(use --force to convert anyway)")
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
	for _, warning := range tz.WarningsForZones(source, targets...) {
		fmt.Fprintln(os.Stderr, "warning:", warning)
	}
	printResults(results)
}

func listZones() {
	zones := DateTimeMate.LoadZoneDefinitions()
	for _, abbrev := range slices.Sorted(maps.Keys(zones)) {
		def := zones[abbrev]
		note := ""
		if def.Ambiguous != "" {
			note = " [ambiguous; also: " + def.Ambiguous + "]"
		}
		fmt.Printf("%-6s UTC%s  %s%s\n", abbrev, DateTimeMate.FormatUTCOffset(def.Offset), def.Description, note)
	}
	fmt.Println()
	fmt.Println("Abbreviations always mean the fixed offsets shown, on any date: CET on a")
	fmt.Println("summer date stays UTC+01:00 rather than becoming CEST.")
	fmt.Println("IANA zone names such as America/New_York or Asia/Kolkata are also supported")
	fmt.Println("and preferred: unlike the fixed offsets above, they are DST aware.")
	fmt.Println("List them with: dtmate tz --list-iana")
	fmt.Println("Map abbreviations to IANA zones for diff, dur, fmt, stats, and tz with the")
	fmt.Printf("%s environment variable, for example:\n", DateTimeMate.ZoneAliasesEnvVar)
	fmt.Printf("  %s=\"IST=Asia/Jerusalem|CST=Asia/Shanghai\"\n", DateTimeMate.ZoneAliasesEnvVar)
	fmt.Println("An aliased abbreviation follows that zone's DST rules instead of the")
	fmt.Println("fixed offset above and does not warn.")
}

// listIANAZones prints each IANA zone name with the UTC offset and
// abbreviation currently in effect there
func listIANAZones() {
	now := time.Now()
	fmt.Printf("offsets and abbreviations are those currently in effect (%s)\n", now.Format("2006-01-02"))
	for _, name := range DateTimeMate.ListIANAZones() {
		loc, err := time.LoadLocation(name)
		if err != nil {
			continue
		}
		abbrev, offset := now.In(loc).Zone()
		fmt.Printf("%-32s UTC%s (%s)\n", name, DateTimeMate.FormatUTCOffset(offset), abbrev)
	}
}
