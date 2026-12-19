# Compatibility notes since 1.23.0

## 1.27.0

The new [`stats` command](cli.md#statistics) summarizes a list of dates or
times. The Go package adds `NewStats` and its options, `StatsResult`,
`StatsSourceError`, `ErrNoTimeOfDay` and `ErrNoDate`. Existing commands and
functions behave as before.

## 1.26.0

`conv`, `durmath` and `tz` now [accept more than two arguments](cli.md#commands).
The Go package adds `ConvertTimeZones`, `WarningsForZones`, `ConvertDurations`
and `DurMathWithOthers`. The `DurMath` struct has a new `Others` field.

Several fixes can change results.

* A time skipped by a clock change now returns an error. A date alone means
  the start of that day, even where clocks change at midnight.
* When a calendar calculation in `dur` lands on a skipped time, the result
  moves forward to the first valid time. Previously it could move back into
  the previous day. Repeated calendar dates keep the original time of day
  after the change. See [calendar arithmetic](parsing.md#calendar-arithmetic).
* In `dur` and `durmath`, specifying only `--add=false` or `--sub=false`
  now returns an error. Previously either flag alone selected subtraction.
* In `conv`, `" -1h30m"` and `"-1h30m"` both mean −90 minutes. Multiple
  leading minus signs such as `--1h30m` are an error.

## 1.25.0

`diff`, `dur` and `fmt` now honor [`DTMATE_TZ_ALIASES`](time-zones.md#aliases)
as `tz` already did. Aliased abbreviations follow the named zone's daylight
saving rules, which can change results. Invalid settings cause exit status 1
even when the input contains no abbreviation.

Go callers can opt in with `DiffWithAliases`, `DurWithAliases`,
`ReformatWithAliases` and `ZoneAmbiguityWarningsWithAliases`. Calls without
aliases keep their previous behavior.

## 1.24.0

Shared parsing and converter source fields recognize
[ten additional abbreviations](zone-coverage.md). Abbreviation definitions
override the host's local meaning and keep a fixed offset during arithmetic.
Unsupported names and contradictory numeric offsets now fail. Converter
aliases and custom definitions also apply to embedded abbreviation fields.

On a New York host, a summer input of `06:20:19 EST` previously displayed
as `07:20:19 EDT`. It now displays as `06:20:19 EST`, preserving the same
instant. Where a name has several geographic meanings, the instant can also
change. In Shanghai, `CST` switched from the local UTC+08:00 to the table's
North American UTC−06:00.

Target resolution, local parsing of dates without zones, IANA daylight saving
rules and pre-1970 conversion restrictions remain unchanged.

Successful `diff`, `dur` and `fmt` calls now write [ambiguity warnings](time-zones.md#warnings)
to stderr. So does `tz` for embedded source fields. Stdout, exit codes and
`-n` behavior stay the same. Library callers opt in to warning collection.
