# DateTimeMate

`dtmate` is a command-line tool and Go package for date and time arithmetic,
time zone conversion, date formatting and statistics on dates and times.

## Installation

Download a [binary release](https://github.com/jftuga/DateTimeMate/releases) or install with Go.

```sh
go install -ldflags="-s -w" github.com/jftuga/DateTimeMate/cmd/dtmate@latest
```

On macOS or Linux you can also use Homebrew.

```sh
brew tap jftuga/homebrew-tap
brew update
brew install jftuga/tap/dtmate
```

## Command line

```console
$ dtmate diff 09:15 17:30
8 hours 15 minutes

$ dtmate diff 09:15 17:30 -b
8h15m

$ dtmate dur 2024-02-28 1D -a -r 2 -f "%F"
2024-02-29
2024-03-01

$ dtmate durmath 8h 45m 10m -s
7 hours 5 minutes

$ dtmate conv 5400s hm
1 hour 30 minutes

$ dtmate fmt 20240722 "%A, %B %d, %Y"
Monday, July 22, 2024

$ dtmate tz "2024-07-01 12:00 UTC" America/New_York Europe/Paris
2024-07-01 08:00:00 -0400 EDT
2024-07-01 14:00:00 +0200 CEST

$ dtmate stats 23:50 00:10 23:40 00:20
count:    4
earliest: 23:40:00
latest:   00:20:00
range:    40 minutes
mean:     00:00:00
median:   00:00:00
stddev:   18 minutes 15 seconds
```

Use `-a` to add, `-s` to subtract and `-b` for brief output.
Write durations as `1h30m` or `"1 hour 30 minutes"`.

By default, `stats` answers "what time of day does this usually happen?"
Add `--dates` to answer "when did these things happen?" See
[statistics](docs/cli.md#statistics).

Run `dtmate --examples` for more examples or `dtmate <command> --help` for options.

## Go package

```sh
go get github.com/jftuga/DateTimeMate
```

```go
package main

import (
	"fmt"
	"log"

	"github.com/jftuga/DateTimeMate"
)

func main() {
	diff := DateTimeMate.NewDiff(
		DateTimeMate.DiffWithStart("09:15"),
		DateTimeMate.DiffWithEnd("17:30"),
	)
	result, _, err := diff.CalculateDiff()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result) // 8 hours 15 minutes
}
```

## Documentation

* [Command-line usage](docs/cli.md) and [examples](docs/examples.txt)
* [Go package examples](docs/library.md)
* [Date formats and duration units](docs/parsing.md)
* [Time zones and aliases](docs/time-zones.md) and [abbreviation table coverage](docs/zone-coverage.md)
* [Compatibility notes](docs/compatibility.md)

## License

[MIT](LICENSE)

## Disclosure Notification

This program is my own original idea and was completely developed
on my own personal time, for my own personal benefit, and on my
personally owned equipment.
