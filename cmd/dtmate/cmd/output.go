// output.go prints command results. Commands compute and format every result
// before calling it, so a failed command writes nothing to stdout.

package cmd

import (
	"fmt"
	"strings"
)

// printResults prints one result per line, or a single comma-delimited line
// with no trailing newline when -n/--nonewline is set
func printResults(results []string) {
	if optRootNoNewline {
		fmt.Print(strings.Join(results, ","))
		return
	}
	fmt.Println(strings.Join(results, "\n"))
}
