# Date formats and duration units

## Dates and times

DateTimeMate accepts the following formats. Empty input, unrecognized formats
and impossible values such as `2024-02-30` and `08:61:00` return errors.

* ISO-style dates and times accept `-`, `.` or `/` between date fields, with
  or without leading zeroes. Separate the time with a space or `T`. Fractional
  seconds and a zone or offset are optional, as in `2024-06-01T11:22:33.456Z`.
  A year or year and month alone also work (`2024`, `2024-01`).
* Month names work in forms such as `Jan 2, 2024`, `January 2, 2024 08:30:00`,
  `2-Jan-2024 08:21:44` and `Jan 2 15:04:05 2024`. The last form accepts an
  optional weekday and zone. RFC 822, 850, 1036 and 1123, UnixDate and
  RubyDate formats are also supported.
* Times accept a 24-hour clock or AM/PM in either case, with or without a
  space. A time alone (`08:30`, `3:04pm`, `11:00 AM`, `12:34:56.1234`) refers
  to today. In `dtmate tz`, `08:30 CET` uses today's date in CET.
  `dtmate stats` uses only the [time of day](cli.md#times-of-day), unless you
  add `--dates`.
* `now` and `today` mean the current time. `yesterday` and `tomorrow` are
  exactly 24 hours before or after it, even across daylight saving changes.

### Slash dates

`01/02/2024` defaults to January 2 and produces a warning. Set
`DTMATE_DATE_ORDER=DMY` for day/month/year or `DTMATE_DATE_ORDER=MDY` to
explicitly select month/day/year. Either setting suppresses the warning.
A field greater than 12 resolves the order on its own, as in `25/12/2024`.

The same rules apply to short years such as `1/2/24`. Years 69–99 mean
1969–1999 and 00–68 mean 2000–2068.

### Numeric input

| Digits | Meaning | Example |
| --- | --- | --- |
| 4 | Year | `2024` |
| 8 | Date | `20240101` |
| 10 | Unix seconds | `1700265600` |
| 13 | Unix milliseconds | `1700265600000` |
| 14 | Date and time | `20240101080102` |

Other lengths and negative timestamps are rejected. For dates before 1970,
use a date string such as `1950-01-01`. Time zone conversion also requires
`tz --force` for those dates.

### Clock changes

A date alone means the start of the day. That can be 01:00 where the clocks
skip midnight, as in Santiago on 2024-09-08. When midnight occurs twice,
DateTimeMate uses the first one.

An explicit time skipped by a clock change is an error. For example,
`2024-03-10 02:30:00` never occurred in New York. This applies to local
time, IANA zones in `tz` and [aliases](time-zones.md#aliases). Numeric
offsets and fixed abbreviations have no clock changes.

By default, `dtmate stats` ignores dates, so it accepts `2024-03-10 02:30:00`
as the time of day 02:30. With `--dates`, the rules above apply.

## Duration units

Write `3 weeks 4 days 5 hours` or `3W4D5h`. Long names are case-insensitive.
Brief units are case-sensitive.

| Brief | Units |
| --- | --- |
| `Y W D` | years, weeks, days |
| `h m s` | hours, minutes, seconds |
| `ms us ns` | milliseconds, microseconds, nanoseconds |

Months vary in length and are unsupported. Use decimal amounts such as
`90` or `1.5`. The parser rejects `NaN`, `Inf`, exponents (`1e2`) and hex
(`0x1p4`). The `conv` command also accepts negative amounts such as
`"1 year -30 days"`.

### Calendar arithmetic

In `dur`, whole years, weeks and days advance the calendar. Hours and smaller
units measure elapsed time. Adding `1D` can therefore differ from adding `24h`.

If a calendar calculation lands on a skipped time, the result is the first
time after the change. Later repetitions return to the original time of day
unless the duration includes smaller units or fractional amounts.

Use `-r` for up to 1,000,000 repetitions. An `-u` limit must be after the
start when adding and before it when subtracting.

### Conversions

Unit conversions use 365.25 days per year. The default display of `diff`
counts 365 days per year. Use `diff -c Y` to convert to years directly.

Durations stored in integer nanoseconds span about ±292 years. Integral
amounts are exact within that range. Fractional amounts use `float64`
precision (about 15–16 significant digits).

As an input duration, `1ms` means one millisecond. As a conversion target,
`ms` means minutes and seconds and produces a warning on stderr. Use `.ms`
or `milliseconds` for milliseconds. The targets `us` and `ns` work on their
own. A dot separates whole and fractional seconds in a combined target.

```console
$ dtmate conv 62345ms ms.ms
1 minute 2 seconds 345 milliseconds
```
