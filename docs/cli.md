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

Quote values that contain spaces. For example, `dtmate tz "12:00 UTC" JST`
converts noon UTC to Japan Standard Time. Without the quotes, `dtmate tz
12:00 UTC JST` converts local noon to both UTC and JST and warns about the
missing source zone.

Likewise, `dtmate conv 1h 30m m` prints two results, 60 minutes and 30 minutes.
Use `dtmate conv 1h30m m` for 90 minutes. In `dtmate durmath 1h 30m 45m -s`,
both 30 and 45 minutes are subtracted from one hour.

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
  This applies to repeated dates, multiple durations and multiple target
  zones.

```console
$ echo 15:16:15,15:17 | dtmate diff -i
45 seconds

$ dtmate dur 15:20 5m -s -u 15:00 -f "%R" -n
15:15,15:10,15:05,15:00
```

If an argument to `conv`, `durmath` or `tz` is invalid, the command reports
the error on stderr and exits with status 1. It writes no partial results
to stdout.

See [date formats and duration units](parsing.md) for accepted inputs,
including relative dates and Unix timestamps.
