package cmd

import (
	"fmt"
	"os"

	"github.com/jftuga/DateTimeMate"
)

// printSourceZoneWarnings collects diagnostics only after the complete CLI
// operation has succeeded, using the same aliases the operation used so that
// an aliased abbreviation never warns. It deduplicates across sources in
// argument order; the library's quiet parser avoids repeating existing
// slash-date diagnostics.
func printSourceZoneWarnings(aliases map[string]string, sources ...string) {
	seen := make(map[string]bool)
	for _, source := range sources {
		if source == "" {
			continue
		}
		for _, message := range DateTimeMate.ZoneAmbiguityWarningsWithAliases(source, aliases) {
			if !seen[message] {
				fmt.Fprintln(os.Stderr, "warning:", message)
				seen[message] = true
			}
		}
	}
}
