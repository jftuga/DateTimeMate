# Using dtmate

Run `dtmate --help` for a list of commands, `dtmate <command> --help` for
options or `dtmate --help-all` for parsing and conversion rules. The
[full set of examples](examples.txt) is also available with `dtmate -e`
or `dtmate --examples`.

## Commands

| Command | What it does |
| --- | --- |
| `dtmate diff START END` | Print the elapsed time from START to END. |
| `dtmate dur START DURATION` | Add (`-a`) or subtract (`-s`) a duration from a date or time. |
| `dtmate durmath FIRST SECOND ...` | Add the durations (`-a`) or subtract all later durations from the first (`-s`). |
| `dtmate conv SOURCE ... UNITS` | Convert each duration to the units in the last argument. |
| `dtmate fmt DATE FORMAT` | Format a date or time with strftime specifiers. |
| `dtmate tz DATE ZONE ...` | Convert a date or time to each [time zone](time-zones.md) in order. |
| `dtmate stats DATE ...` | Print the mean, median, range and standard deviation of dates or times. See [statistics](#statistics). |

Quote values that contain spaces. For example, `dtmate tz "12:00 UTC" JST`
converts noon UTC to Japan Standard Time. Without the quotes, `dtmate tz
12:00 UTC JST` converts local noon to both UTC and JST and warns about the
missing source zone.

Likewise, `dtmate conv 1h 30m m` prints two results, 60 minutes and 30 minutes.
Use `dtmate conv 1h30m m` for 90 minutes. In `dtmate durmath 1h 30m 45m -s`,
both 30 and 45 minutes are subtracted from one hour.

## Statistics

`stats` can answer two different questions about the same list.

| Question | Command | What it compares |
| --- | --- | --- |
| What time of day does this usually happen? | `dtmate stats` | Times of day. Dates are ignored. |
| When did these things happen? | `dtmate stats --dates` | Full dates and times. |

For example, `bedtimes.txt` holds four bedtimes.

```text
2026-12-14 23:50
2026-12-16 00:10
2026-12-16 23:40
2026-12-18 00:20
```

**What time of day does this usually happen?** Around midnight, give or take
18 minutes.

```console
$ dtmate stats -i < bedtimes.txt
count:    4
earliest: 23:40:00
latest:   00:20:00
range:    40 minutes
mean:     00:00:00
median:   00:00:00
stddev:   18 minutes 15 seconds
```

**When did these things happen?** Over about three days in mid-December.
The mean is the average point in time, not a usual bedtime.

```console
$ dtmate stats -i --dates < bedtimes.txt
count:    4
earliest: 2026-12-14 23:50:00 -0500 EST
latest:   2026-12-18 00:20:00 -0500 EST
range:    3 days 30 minutes
mean:     2026-12-16 12:00:00 -0500 EST
median:   2026-12-16 11:55:00 -0500 EST
stddev:   1 day 7 hours 6 minutes 51 seconds
```

### Times of day

* Times on both sides of midnight are treated as one group. `earliest` and
  `latest` follow that group, so `earliest` can be 23:40 when `latest` is 00:20.
* The time is used as written, in its own zone. `09:00:00 -0500` and
  `09:10:00 +0100` on any dates average to 09:05.
* Unix timestamps and `now` use the local time of day. Set `TZ` to use
  another zone, as in `TZ=UTC dtmate stats -i`.
* A date without a time, such as `2024-01-01`, is an error.
* If the standard deviation is over 3 hours 30 minutes, a warning on stderr
  says the times are too spread out for a meaningful mean. Two separate
  groups, such as clock-ins and clock-outs, can cause this. Summarize them
  separately. The warning is a guide and can miss short lists.

### Dates

* A time without a date, such as `23:50`, is an error. A date without a time
  means the start of the day.
* The mean and median are shown in the zone of the earliest value.
* [Ambiguous slash dates](parsing.md#slash-dates) produce one warning, not one
  for each value.
* Like `diff`, this measures elapsed time. In New York, the mean of
  `2024-03-01` and `2024-03-31` is 00:30 on March 16, because the clocks
  moved forward between them.

### Options

* `-i` reads one value per line and skips blank lines. Commas don't separate
  values, because dates can contain them.
* `-b` shortens the range and standard deviation, as in `18m15s`.
* The standard deviation is the sample standard deviation, which divides by
  one less than the count. It is left out when there is only one value.
* Times are shown in whole seconds. The range and standard deviation are
  rounded to the nearest second, or microsecond if under one second.

## Input and output

* `diff -i` reads `start,end` on one line or one value per line from standard
  input. Use two lines if either date contains a comma.
* `diff` and `durmath` give signed results. Use `-A` for the absolute value
  or `-c` to select [output units](parsing.md#duration-units).
* `diff`, `durmath` and `conv` accept `-b` for brief output and `-d N` to
  round the smallest target unit to N decimal places. With `diff` and
  `durmath`, use `-d` with `-c`.
* `dur` can repeat a calculation a fixed number of times (`-r`) or until
  the next result would pass a limit (`-u`). Choose one. Use `-f` to
  format the results.
* `dtmate fmt --list` lists the format specifiers for `fmt`, `dur -f` and
  `tz --format`. In `tz`, the short flag `-f` means `--force`.
* `-n` suppresses the final newline and joins multiple results with commas.
  This applies to repeated dates, multiple durations, multiple target
  zones and the lines of `stats`.

```console
$ echo 15:16:15,15:17 | dtmate diff -i
45 seconds

$ dtmate dur 15:20 5m -s -u 15:00 -f "%R" -n
15:15,15:10,15:05,15:00
```

If an argument to `conv`, `durmath`, `stats` or `tz` is invalid, the command
reports the error on stderr and exits with status 1. It writes no partial
results to stdout.

See [date formats and duration units](parsing.md) for accepted inputs,
including relative dates and Unix timestamps.
