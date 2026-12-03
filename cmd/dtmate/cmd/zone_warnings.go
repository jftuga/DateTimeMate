package cmd

import (
	"fmt"
	"os"

	"github.com/jftuga/DateTimeMate"
)

// printSourceZoneWarnings collects diagnostics only after the complete CLI
// operation has succeeded. It deduplicates across sources in argument order;
// the library's quiet parser avoids repeating existing slash-date diagnostics.
func printSourceZoneWarnings(sources ...string) {
	seen := make(map[string]bool)
	for _, source := range sources {
		if source == "" {
			continue
		}
		for _, message := range DateTimeMate.ZoneAmbiguityWarnings(source) {
			if !seen[message] {
				fmt.Fprintln(os.Stderr, "warning:", message)
				seen[message] = true
			}
		}
	}
}
