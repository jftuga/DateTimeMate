// stats.go implements the 'stats' sub-command, which summarizes a list of
// date/times given as arguments or, with -i/--stdin, one per line. By default
// it compares times of day and ignores dates; --dates compares the full
// date/times.

package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jftuga/DateTimeMate"
	"github.com/spf13/cobra"
)

// statsCmd represents the stats command
var statsCmd = &cobra.Command{
	Use:   "stats [date/time]...",
	Short: "Output the mean, median, range, and standard deviation of date/times",
	Long: `Output the count, earliest, latest, range, mean, median, and sample standard
deviation of a list of date/times.

By default, dates are ignored and only the times are compared:
  "what time of day does this usually happen?"
Times on both sides of midnight are handled: 23:50 and 00:10 average to 00:00.

With --dates, the full date/times are compared:
  "when did these things happen?"`,
	Example: `  dtmate stats 23:50 00:10 23:40 00:20
  dtmate stats --dates "2026-12-14 23:50" "2026-12-16 00:10"
  dtmate stats -i < times.txt`,
	Args: func(cmd *cobra.Command, args []string) error {
		if optStatsReadFromStdin {
			if len(args) != 0 {
				return errors.New("-i/--stdin cannot be combined with date/time arguments")
			}
			return nil
		}
		return cobra.MinimumNArgs(1)(cmd, args)
	},
	Run: func(cmd *cobra.Command, args []string) {
		if !optStatsReadFromStdin {
			outputStats(args, argumentName)
			return
		}
		values, lineNumbers, err := readValues(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		outputStats(values, func(index int) string {
			return fmt.Sprintf("line %d", lineNumbers[index])
		})
	},
}

var optStatsDates bool
var optStatsReadFromStdin bool
var optStatsBrief bool

func init() {
	rootCmd.AddCommand(statsCmd)
	statsCmd.Flags().BoolVar(&optStatsDates, "dates", false, "compare full date/times instead of only the times of day")
	statsCmd.Flags().BoolVarP(&optStatsReadFromStdin, "stdin", "i", false, "read one date/time per line from STDIN instead of arguments")
	statsCmd.Flags().BoolVarP(&optStatsBrief, "brief", "b", false, "output durations in brief format, such as: 1W2D3h4m5s")
}

// argumentName names the command-line argument at a zero-based index
func argumentName(index int) string {
	return fmt.Sprintf("argument %d", index+1)
}

// readValues reads one value per line from r, skipping blank lines; it also
// returns the line number of each value for error messages
func readValues(r io.Reader) ([]string, []int, error) {
	var values []string
	var lineNumbers []int
	input := bufio.NewScanner(r)
	for lineNumber := 1; input.Scan(); lineNumber++ {
		value := strings.TrimSpace(input.Text())
		if value == "" {
			continue
		}
		values = append(values, value)
		lineNumbers = append(lineNumbers, lineNumber)
	}
	if err := input.Err(); err != nil {
		return nil, nil, err
	}
	if len(values) == 0 {
		return nil, nil, errors.New("no input on stdin: expected one date/time per line")
	}
	return values, lineNumbers, nil
}

// statsError rewrites a library error to name the source as the user gave it
// and to mention the --dates flag when the wrong mode was selected
func statsError(err error, sourceName func(index int) string) error {
	var sourceErr *DateTimeMate.StatsSourceError
	if !errors.As(err, &sourceErr) {
		return err
	}
	name := sourceName(sourceErr.Index)
	switch {
	case errors.Is(err, DateTimeMate.ErrNoTimeOfDay):
		return fmt.Errorf("%s: %w; use --dates to include dates", name, sourceErr.Err)
	case errors.Is(err, DateTimeMate.ErrNoDate):
		return fmt.Errorf("%s: %w; remove --dates to compare times of day", name, sourceErr.Err)
	}
	return fmt.Errorf("%s: %w", name, sourceErr.Err)
}

// outputStats prints the statistics of values; sourceName names the value at
// a zero-based index for error messages
func outputStats(values []string, sourceName func(index int) string) {
	aliases := zoneAliasesFromEnv()
	stats := DateTimeMate.NewStats(
		DateTimeMate.StatsWithSources(values...),
		DateTimeMate.StatsWithDates(optStatsDates),
		DateTimeMate.StatsWithBrief(optStatsBrief),
		DateTimeMate.StatsWithAliases(aliases))
	lines, result, err := stats.CalculateStats()
	if err != nil {
		fmt.Fprintln(os.Stderr, statsError(err, sourceName))
		os.Exit(1)
	}
	if optStatsDates {
		// the zone does not affect a time of day as written
		printSourceZoneWarnings(aliases, values...)
	}
	if result.Spread {
		fmt.Fprintln(os.Stderr, "warning: these times are too spread out for a meaningful mean")
	}
	printResults(lines)
}
