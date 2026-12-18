package cmd

import (
	"errors"
	"fmt"
	"github.com/jftuga/DateTimeMate"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// durCmd represents the dur command
var durCmd = &cobra.Command{
	Use:   "dur [from] [duration]",
	Short: "Output a date/time when given a starting date/time and duration",
	Example: `  dtmate dur now 1D2h -a
  dtmate dur today 7h10m -a -u tomorrow`,
	Args: cobra.MatchAll(cobra.ExactArgs(2)),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireOperation(optDurAdd, optDurSub); err != nil {
			return err
		}
		outputDur(args[0], args[1], optDurUntil, optDurFormat, optDurRepeat)
		return nil
	},
}

var (
	optDurAdd    bool
	optDurSub    bool
	optDurUntil  string
	optDurFormat string
	optDurRepeat int
)

func init() {
	rootCmd.AddCommand(durCmd)
	durCmd.Flags().BoolVarP(&optDurAdd, "add", "a", false, "add the duration to the starting date/time")
	durCmd.Flags().BoolVarP(&optDurSub, "sub", "s", false, "subtract the duration from the starting date/time")
	durCmd.Flags().StringVarP(&optDurUntil, "until", "u", "", "repeat duration until this date/time is exceeded")
	durCmd.Flags().StringVarP(&optDurFormat, "format", "f", "", "output results with strftime formatting")
	durCmd.Flags().IntVarP(&optDurRepeat, "repeat", "r", 0, "repeat the -a or -s duration this number of times (mutually exclusive with -u)")
	durCmd.MarkFlagsOneRequired("add", "sub")
	durCmd.MarkFlagsMutuallyExclusive("add", "sub")
	durCmd.MarkFlagsMutuallyExclusive("repeat", "until")
	durCmd.SetFlagErrorFunc(negativeDurationHint("dur", "Use -s/--sub to subtract, e.g.:\n  dtmate dur now 1h -s"))
}

// requireOperation rejects --add=false or --sub=false on its own. Cobra's flag
// groups only check that one of the flags was given, not that it is true.
func requireOperation(add, sub bool) error {
	if !add && !sub {
		return errors.New("no operation selected: use -a/--add or -s/--sub")
	}
	return nil
}

// negativeDurationHint returns a cobra flag-error function for the given verb
// that rewrites the cryptic pflag error produced when a user passes a
// negative-looking duration (e.g. "-1h") into a clear message containing the
// given hint. Any other flag error is returned unchanged.
func negativeDurationHint(verb, hint string) func(*cobra.Command, error) error {
	return func(cmd *cobra.Command, err error) error {
		if isNegativeNumberFlagError(err) {
			return fmt.Errorf("'%s' does not accept negative durations.\n%s\n", verb, hint)
		}
		return err
	}
}

// isNegativeNumberFlagError reports whether a pflag error was caused by a
// negative-looking positional argument (e.g. "-1h" or "-05:00") being
// parsed as a cluster of shorthand flags
func isNegativeNumberFlagError(err error) bool {
	const marker = "unknown shorthand flag: '"
	msg := err.Error()
	i := strings.Index(msg, marker)
	if i == -1 || i+len(marker) >= len(msg) {
		return false
	}
	c := msg[i+len(marker)]
	return c >= '0' && c <= '9'
}

func outputDur(from, duration, until, format string, repeat int) {
	aliases := zoneAliasesFromEnv()
	dur := DateTimeMate.NewDur(
		DateTimeMate.DurWithFrom(from),
		DateTimeMate.DurWithDur(duration),
		DateTimeMate.DurWithUntil(until),
		DateTimeMate.DurWithRepeat(repeat),
		DateTimeMate.DurWithOutputFormat(format),
		DateTimeMate.DurWithAliases(aliases))

	var allResults []string
	var err error
	if optDurAdd {
		allResults, err = dur.Add()
	} else {
		allResults, err = dur.Sub()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	printSourceZoneWarnings(aliases, from, until)
	printResults(allResults)
}
