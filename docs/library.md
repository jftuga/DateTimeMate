# Go package examples

Install the package with `go get github.com/jftuga/DateTimeMate`.
The [README](../README.md#go-package) shows a complete program.
Each section below uses its own variables inside `main` and imports
`fmt`, `log` and `github.com/jftuga/DateTimeMate`. The warnings example
also uses `os`.

See [date formats and duration units](parsing.md) for accepted inputs.

## Difference between dates

```go
start := "2024-06-01"
end := "2024-08-05 00:01:02"
brief := true
diff := DateTimeMate.NewDiff(
	DateTimeMate.DiffWithStart(start),
	DateTimeMate.DiffWithEnd(end),
	DateTimeMate.DiffWithBrief(brief))
result, duration, err := diff.CalculateDiff()
if err != nil {
	log.Fatal(err)
}
fmt.Println(result, duration) // 9W2D1m2s 1560h1m2s
```

## Add a duration repeatedly

```go
from := "2024-06-01"
d := "1 year 7 days 6 hours 5 minutes"
until := "2027-06-22 18:15:11"
ofmt := "%Y%m%d.%H%M%S"
dur := DateTimeMate.NewDur(
	DateTimeMate.DurWithFrom(from),
	DateTimeMate.DurWithDur(d),
	DateTimeMate.DurWithUntil(until),
	DateTimeMate.DurWithOutputFormat(ofmt))
add, err := dur.Add()
if err != nil {
	log.Fatal(err)
}
fmt.Println(add) // [20250608.060500 20260615.121000 20270622.181500]
```

## Convert duration units

```go
source := "1367h29m13s"
target := "Dhms" // days, hours, minutes, seconds
conv := DateTimeMate.NewConv(
	DateTimeMate.ConvWithSource(source),
	DateTimeMate.ConvWithTarget(target))
newDuration, err := conv.ConvertDuration()
if err != nil {
	log.Fatal(err)
}
fmt.Println("new duration:", newDuration) // 56 days 23 hours 29 minutes 13 seconds

// convert several sources with the same settings (conv.Source is ignored)
durations, err := conv.ConvertDurations("36h", "90m")
if err != nil {
	log.Fatal(err)
}
fmt.Println(durations) // [1 day 12 hours 1 hour 30 minutes]
```

## Reformat a date

```go
source := "Mon Jul 22 08:40:33 EDT 2024"
outputFormat := "%F %T"
newFormat, err := DateTimeMate.Reformat(source, outputFormat)
if err != nil {
	log.Fatal(err)
}
fmt.Println("new format:", newFormat) // 2024-07-22 08:40:33
```

## Add and subtract durations

```go
first := "1 hour 30 minutes"
second := "45 minutes"
dm := DateTimeMate.NewDurMath(
	DateTimeMate.DurMathWithFirst(first),
	DateTimeMate.DurMathWithSecond(second))
sum, err := dm.Add()
if err != nil {
	log.Fatal(err)
}
fmt.Println(sum) // 2 hours 15 minutes
difference, err := dm.Sub()
if err != nil {
	log.Fatal(err)
}
fmt.Println(difference) // 45 minutes

// further operands are added, or subtracted from the first
dm = DateTimeMate.NewDurMath(
	DateTimeMate.DurMathWithFirst("8h"),
	DateTimeMate.DurMathWithSecond("45m"),
	DateTimeMate.DurMathWithOthers("10m", "5m"))
difference, err = dm.Sub()
if err != nil {
	log.Fatal(err)
}
fmt.Println(difference) // 7 hours
```

## Summarize dates and times

By default, `Stats` answers "what time of day does this usually happen?" It
ignores dates and handles times on both sides of midnight.

```go
stats := DateTimeMate.NewStats(
	DateTimeMate.StatsWithSources("23:50", "00:10", "23:40", "00:20"))
lines, result, err := stats.CalculateStats()
if err != nil {
	log.Fatal(err)
}
fmt.Println(lines[6])                    // stddev:   18 minutes 15 seconds
fmt.Println(result.Mean.Format("15:04")) // 00:00
```

Use `StatsWithDates` to answer "when did these things happen?" instead.

```go
stats = DateTimeMate.NewStats(
	DateTimeMate.StatsWithSources("2026-12-14", "2026-12-16"),
	DateTimeMate.StatsWithDates(true))
_, result, err = stats.CalculateStats()
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Mean.Format("2006-01-02"), result.Range) // 2026-12-15 48h0m0s
```

`CalculateStats` returns formatted lines and a `StatsResult`. Its `Earliest`,
`Latest`, `Mean` and `Median` fields are `time.Time` values. `Range` and
`StdDev` are `time.Duration` values and are not rounded for display.

* Without `StatsWithDates`, the times carry the placeholder date 0000-01-01
  UTC. Use only their time of day. `Latest` can be before `Earliest` when
  the times cross midnight.
* `Spread` is true when the times of day are too spread out for a meaningful
  mean. The library doesn't print this warning.
* A source that can't be used returns a `*StatsSourceError` with its index.
  It wraps `ErrNoTimeOfDay` for a date without a time, or `ErrNoDate` for a
  time without a date when dates are included.
* `StatsWithBrief` shortens durations in the formatted lines and
  `StatsWithAliases` takes a [zone alias map](time-zones.md#aliases).

See [statistics](cli.md#statistics) for the rules both modes follow.

## Convert between time zones

```go
conv := DateTimeMate.NewTimeZoneConverter(
	DateTimeMate.TimeZoneConverterWithZoneAbbrevs(DateTimeMate.LoadZoneDefinitions()))
result, err := conv.ConvertTimeZone("2024-01-15 12:00:00 UTC", "America/New_York")
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Format("2006-01-02 15:04:05 MST")) // 2024-01-15 07:00:00 EST

// convert to several zones. Results are in the order of the targets
results, err := conv.ConvertTimeZones("2024-01-15 12:00:00 UTC", "America/New_York", "JST")
if err != nil {
	log.Fatal(err)
}
for _, r := range results {
	fmt.Println(r.Format("15:04 MST")) // 07:00 EST, then 21:00 JST
}

// pin ambiguous abbreviations to a specific IANA zone
aliases, err := DateTimeMate.ParseZoneAliases("IST=Asia/Jerusalem")
if err != nil {
	log.Fatal(err)
}
conv = DateTimeMate.NewTimeZoneConverter(
	DateTimeMate.TimeZoneConverterWithZoneAbbrevs(DateTimeMate.LoadZoneDefinitions()),
	DateTimeMate.TimeZoneConverterWithAliases(aliases))
result, err = conv.ConvertTimeZone("2024-07-15 12:00:00 UTC", "IST")
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Format("2006-01-02 15:04:05 MST")) // 2024-07-15 15:00:00 IDT
```

## Collect time zone warnings

```go
source := "Wed Dec  2 06:20:19 EST 2026"
formatted, err := DateTimeMate.Reformat(source, "%Y-%m-%dT%H:%M:%S %z %Z")
if err != nil {
	log.Fatal(err)
}
fmt.Println(formatted) // 2026-12-02T06:20:19 -0500 EST
for _, warning := range DateTimeMate.ZoneAmbiguityWarnings(source) {
	fmt.Fprintln(os.Stderr, "warning:", warning)
}
```

Pass the same [alias map](time-zones.md#aliases) to the operation and the
warning helper. The aliased abbreviation follows the zone’s daylight saving
rules and produces no warning.

```go
aliases, err := DateTimeMate.ParseZoneAliases("EST=America/New_York")
if err != nil {
	log.Fatal(err)
}
formatted, err = DateTimeMate.ReformatWithAliases("2026-07-04 12:00:00 EST", "%F %T %z %Z", aliases)
if err != nil {
	log.Fatal(err)
}
fmt.Println(formatted) // 2026-07-04 12:00:00 -0400 EDT
fmt.Println(DateTimeMate.ZoneAmbiguityWarningsWithAliases("2026-07-04 12:00:00 EST", aliases)) // []
```

`DiffWithAliases`, `DurWithAliases` and `StatsWithAliases` take the same map.
After a successful `ConvertTimeZone`, use that converter's `Warnings(source, target)` method to
honor its aliases and custom definitions. After `ConvertTimeZones`, use
`WarningsForZones(source, targets...)`.

See also the [example program](https://github.com/jftuga/DateTimeMate/blob/main/cmd/example/main.go).

## Acknowledgements

The CLI uses [Cobra](https://github.com/spf13/cobra). Date formatting
uses [strftime](https://github.com/lestrrat-go/strftime).

The fallback parser's layout table (`internal/dtparse`) is partly derived
from the layout list in [carbon](https://github.com/golang-module/carbon)
(MIT License).
