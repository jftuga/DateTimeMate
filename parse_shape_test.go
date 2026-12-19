// parse_shape_test.go checks that the shared parser reports which parts of a
// date/time the source spelled out: a date, a time of day, or both. The shape
// must not affect any parsed value, which the other parser tests cover.
package DateTimeMate

import (
	"testing"
	"time"
)

func TestSourceShape(t *testing.T) {
	groups := []struct {
		name    string
		shape   sourceShape
		sources []string
	}{
		{name: "time only", shape: shapeTimeOnly, sources: []string{
			"23:50", "8:30", "12:34:56.1234", "3:04pm", "11:00 AM", "11:00:05 pm",
		}},
		{name: "date only", shape: shapeDateOnly, sources: []string{
			"2026-12-14", " 2026-12-14 ", "2026-1-2", "2026.12.14", "2026/12/14",
			"2026-12", "2026.12", "2026/12", "2026", "20261214",
			"12/14/2026", "14/12/2026", "12/14/26", "1/2/2026",
			"Jan 2, 2024", "January 2, 2024", "2-Jan-2024",
		}},
		{name: "date and time", shape: shapeDateTime, sources: []string{
			"2026-12-14 23:50", "2026-12-14 23:50:01", "2026-12-14T23:50:01", "2026-1-2T8:5", "2026-12-14 00:00",
			"2026-12-14T23:50:00Z", "2026-12-14 23:50:00 -0500", "2026-12-14 23:50:00 -0500 EST",
			"12/14/2026 8:52 AM", "12/14/2026T08:52", "12/14/26 8:52pm",
			"Jan 2, 2024 3:04pm", "2-Jan-2024 08:21:44", "Jan 2 15:04:05 2024",
			"Wed Dec  2 06:20:19 EST 2026", "Tue, 10 Nov 2009 23:00:00 GMT",
			"20261214080102", "1765720800", "1765720800000",
			"now", "today", "yesterday", "tomorrow",
		}},
	}
	for _, group := range groups {
		for _, source := range group.sources {
			t.Run(group.name+"/"+source, func(t *testing.T) {
				parsed, err := parseDateTimeOrUnixDetailed(source, time.UTC, sharedParseOptions(nil, true))
				if err != nil {
					t.Fatal(err)
				}
				if parsed.shape != group.shape {
					t.Errorf("shape = %d, want %d", parsed.shape, group.shape)
				}
			})
		}
	}
}
