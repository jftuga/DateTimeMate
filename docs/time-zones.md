# Time zones and aliases

Use IANA names such as `America/New_York` or `Europe/Paris` to account for
daylight saving time and historical changes. The `tz` command accepts a
[date or time](parsing.md) followed by one or more target zones. A source
without a zone uses local time.

```console
$ dtmate tz "2024-01-15 12:00 UTC" America/New_York JST
2024-01-15 07:00:00 -0500 EST
2024-01-15 21:00:00 +0900 JST

$ dtmate tz "2024-07-15 12:00 UTC" America/New_York --format "%I:%M %p %Z"
08:00 AM EDT
```

## Zone names and offsets

* `dtmate tz --list-iana` lists IANA names and their current offsets.
  `dtmate tz --list-zones` lists abbreviations and their fixed offsets.
  Both types of names are case-insensitive.
* Use `±HH`, `±HHMM` or `±HH:MM` for a UTC offset. The `UTC` prefix is
  optional except with a single-digit hour, as in `UTC+1` or `UTC+5:30`.
  These forms work for source suffixes and targets. A target can also be
  an offset in seconds, such as `19800` for UTC+05:30.
* Write negative targets as `UTC-05:00` or use `--` before the arguments
  so the CLI won't interpret the minus sign as a flag.
* `GMT±` offsets are unsupported. The IANA name `Etc/GMT+1` means UTC−1.
* Use `--force` to convert dates before 1970. Historical time zone
  data can be unreliable.

```sh
dtmate tz "09:25 UTC+01:00" America/New_York
dtmate tz -- "12:00 UTC" -05:00
```

## Abbreviations

An abbreviation has the same primary meaning on every host. For example,
`CST` means UTC−06:00 even in Shanghai. Summer `EST` stays UTC−05:00 and
winter `EDT` stays UTC−04:00. The offset stays fixed during arithmetic.
Use an IANA zone or an alias for seasonal changes.

This rule applies to trailing fields and embedded names such as
`Wed Dec  2 06:20:19 EST 2026`. The parser preserves the wall clock and
fractional seconds, uppercases abbreviations (`ChST` becomes `CHST`) and
rejects unknown names even if the local system recognizes them.

An explicit offset must agree with the abbreviation. For example,
`2026-12-02 06:20:19 -0500 EST` succeeds, while `-0400 EST`, `+0100 XYZ`
and `+0100 UTC` in the same position fail. Use the numeric offset alone
if the abbreviation has a different meaning where you live.

## Aliases

Set `DTMATE_TZ_ALIASES` to map abbreviations to IANA zones. Separate
entries with a pipe. Keys are case-insensitive.

```sh
export DTMATE_TZ_ALIASES="EST=America/New_York|CST=Asia/Shanghai"
```

With this setting, `2026-07-04 12:00:00 EST` means noon EDT (UTC−04:00).
If the input also gives a numeric offset, the zone's offset must match
at the specified instant. An invalid alias setting causes `diff`, `dur`,
`fmt`, `stats` and `tz` to fail even when the input contains no abbreviation.

## Warnings

After a successful operation, the CLI writes one warning per distinct
ambiguous abbreviation to stderr. The result goes to stdout. An explicit
abbreviation can warn even beside a matching numeric offset. Aliases
suppress the warning and can change the result.

```console
$ dtmate fmt "Wed Dec  2 06:20:19 EST 2026" "%Y-%m-%dT%H:%M:%S %z %Z"
warning: EST is ambiguous: using Eastern Standard Time (North America) (UTC-05:00), not Australian Eastern Standard Time (UTC+10); set DTMATE_TZ_ALIASES="EST=<IANA zone>" to override
2026-12-02T06:20:19 -0500 EST

$ DTMATE_TZ_ALIASES="EST=America/New_York" dtmate fmt "Wed Dec  2 06:20:19 EST 2026" "%Y-%m-%dT%H:%M:%S %z %Z"
2026-12-02T06:20:19 -0500 EST

$ DTMATE_TZ_ALIASES="CST=Asia/Shanghai" dtmate diff "2026-12-02 06:20:19 CST" "2026-12-02 06:20:19 UTC"
8 hours
```

Warnings follow input order for `diff` (including stdin), `dur` (start then
limit), `fmt` (source) and `stats --dates` (all values). Without `--dates`,
`stats` uses times as written, so it gives no zone warnings. The `tz` command
checks targets before the source.
Conversion, formatting and all repetitions must succeed before these
warnings appear. Repetitions don't duplicate warnings. `fmt --list` is quiet.

An abbreviation that appears only in the result causes no warning. With
multiple targets, `tz` also warns if the source has no zone, except for
relative dates and Unix timestamps. Slash-date warnings are separate and
can appear even on failure.

## Go package

The library never reads `DTMATE_TZ_ALIASES`. Pass the map returned by
`ParseZoneAliases` to `TimeZoneConverterWithAliases`, `DiffWithAliases`,
`DurWithAliases`, `StatsWithAliases` or `ReformatWithAliases`.

Source abbreviation lookup tries the alias first, then any custom
`TimeZoneConverter.ZoneAbbrevs` entry, then `LoadZoneDefinitions()`.
This includes embedded fields in RFC 1123 and RFC 822 inputs. The converter
leaves nil or partial maps untouched. Only the converter uses custom entries.
For targets missing from the map, the converter tries IANA names and numeric
offsets without falling back to the built-in abbreviation table.

Check the operation's error before collecting warnings. These helpers
return distinct warnings in the order above and return nil on failure or
when there are no warnings. They don't print or repeat slash-date warnings.

* `ZoneAmbiguityWarnings(source)` covers shared parsing in `Reformat`,
  `Diff`, `Dur` and `Stats`. Use
  `ZoneAmbiguityWarningsWithAliases(source, aliases)` when passing aliases.
* `TimeZoneConverter.Warnings(source, target)` and
  `TimeZoneConverter.WarningsForZones(source, targets...)` use the
  converter's own definitions and aliases.

See the [Go examples](library.md) and [abbreviation table coverage](zone-coverage.md).
