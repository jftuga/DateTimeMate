package cmd

import (
	"fmt"
	DateTimeMate "github.com/jftuga/DateTimeMate"
	"github.com/spf13/cobra"
	"os"
	"regexp"
)

const extendedHelp string = `
DURATION UNITS
  years  weeks  days  hours  minutes  seconds  milliseconds  microseconds  nanoseconds
  example: '1 year 3 days 4 hours 1 minute 6 seconds'

BRIEF UNITS  (date units uppercase, time units lowercase)
  Y  W  D          years, weeks, days
  h  m  s          hours, minutes, seconds
  ms us ns         milliseconds, microseconds, nanoseconds
  examples: 1Y3W4D5h6m7s8ms9us1ns  or  '1Y 3W 4D 5h 6m 7s'

RELATIVE DATE SHORTCUTS
  now, today       the current time
  yesterday        exactly 24 hours before now
  tomorrow         exactly 24 hours after now
  example: dtmate dur today 7h10m -a -u tomorrow

DATE PARSING
  slash dates default to US order: 01/02/2024 is January 2
  set DTMATE_DATE_ORDER=DMY for day/month/year, or MDY to silence the warning
  pure integers: 10 digits are unix seconds, 13 unix milliseconds;
    4, 8, and 14 digits are a year, compact date, and compact date/time

ZONE ABBREVIATIONS
  an abbreviation such as EST means one fixed offset on every date and host:
    EST is always UTC-05:00, even in July; list them with: dtmate tz -l
  an ambiguous abbreviation (EST, CST, IST, ...) uses its primary meaning and
    diff, dur, fmt, and tz warn on stderr after the command succeeds
  DTMATE_TZ_ALIASES maps abbreviations to IANA zones for diff, dur, fmt, and tz;
    separate entries with |, keys are case-insensitive:
    export DTMATE_TZ_ALIASES="EST=America/New_York|IST=Asia/Jerusalem"
  an aliased abbreviation does not warn and follows its zone's DST rules:
    with EST=America/New_York, "2026-07-04 12:00:00 EST" is 12:00 EDT (UTC-04:00)
  an invalid DTMATE_TZ_ALIASES makes those commands fail, even with no
    abbreviation in the input
  numeric offsets such as 2026-07-04T12:00:00-05:00 never warn or use aliases

CONVERSION NOTES
  1 year equals 365.25 days
  months are not a unit; their lengths vary between 28 and 31 days
  durations are limited to about +/-292 years
  a lone ns or us target means that sub-second unit; a lone ms target
    means minutes+seconds and warns (use .ms for milliseconds)
  separate sub-second brief target units with a dot:
    dtmate conv 4321s123456789ns hms.msusns
  use -d to round the smallest unit to N decimal places:
    dtmate diff 2023-10-17 2026-07-04 -c Y -d 2  =>  2.71 years
`

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:     "dtmate",
	Short:   "Compute date/time differences, durations, conversions, and reformatting",
	Version: DateTimeMate.ModVersion,
	Run: func(cmd *cobra.Command, args []string) {
		if optRootShowExamples {
			ShowExamples()
			os.Exit(0)
		}
		if optRootHelpAll {
			cmd.Help() //nolint:errcheck
			fmt.Print(extendedHelp)
			os.Exit(0)
		}

		// the flag values (not Changed) gate the branches above so that
		// explicit --examples=false / --help-all=false still show help
		if len(args) == 0 {
			cmd.Help() //nolint:errcheck
		}
	},
}

var optRootNoNewline bool
var optRootShowExamples bool
var optRootHelpAll bool
var readmeExamplesRegex = regexp.MustCompile(`(?ms)## Command Line Examples.*?shell\n(.*?)` + "```")

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&optRootNoNewline, "nonewline", "n", false, "do not output a newline character")
	rootCmd.Flags().BoolVarP(&optRootShowExamples, "examples", "e", false, "show command-line examples")
	rootCmd.Flags().BoolVar(&optRootHelpAll, "help-all", false, "show help plus duration syntax, brief units, and conversion notes")

	versionTemplate := fmt.Sprintf("dtmate version %s\n%s\n", DateTimeMate.ModVersion, DateTimeMate.ModUrl)
	rootCmd.SetVersionTemplate(versionTemplate)
	rootCmd.CompletionOptions.DisableDefaultCmd = true
	rootCmd.SetUsageTemplate(rootCmd.UsageTemplate() + "\nUse \"dtmate --help-all\" for duration syntax, brief units, and conversion notes.\n")
}

func extractReadmeExamples(markdown string) string {
	matches := readmeExamplesRegex.FindStringSubmatch(markdown)
	if len(matches) == 2 {
		return matches[1]
	}
	return "[Internal Error] Unable to output examples. Check the extractReadmeExamples() function."
}

func ShowExamples() {
	fmt.Println(extractReadmeExamples(DateTimeMate.ReadmeMd))
}
