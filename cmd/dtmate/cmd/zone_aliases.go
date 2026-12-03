package cmd

import (
	"fmt"
	"os"

	"github.com/jftuga/DateTimeMate"
)

// zoneAliasesFromEnv parses DTMATE_TZ_ALIASES for every command that parses
// date/times. An invalid setting fails fast, before any computation, even
// when the input names no abbreviation, so a typo never goes unnoticed.
func zoneAliasesFromEnv() map[string]string {
	aliases, err := DateTimeMate.ParseZoneAliases(os.Getenv(DateTimeMate.ZoneAliasesEnvVar))
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", DateTimeMate.ZoneAliasesEnvVar, err)
		os.Exit(1)
	}
	return aliases
}
