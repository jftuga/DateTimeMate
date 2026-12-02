package dtparse

import (
	"reflect"
	"testing"
	"time"
)

func TestZonedLayoutLiteralProvenance(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		layout, source string
		fields         []ZoneField
	}{
		{"2006-01-02 15:04:05 -0700 MST", "2026-12-02 06:20:19.123456789 +0100 UTC", []ZoneField{{Token: "+0100", Layout: "-0700", Numeric: true, Offset: 3600}, {Token: "UTC", Layout: "MST"}}},
		{time.UnixDate, "Wed Dec  2 06:20:19.123456789 ChST 2026", []ZoneField{{Token: "ChST", Layout: "MST"}}},
		{time.RFC3339Nano, "2026-12-02T06:20:19.123456789-05:00", []ZoneField{{Token: "-05:00", Layout: "Z07:00", Numeric: true, Offset: -18000}}},
		{time.RFC3339Nano, "2026-12-02T06:20:19.123456789Z", []ZoneField{{Token: "Z", Layout: "Z07:00", Numeric: true}}},
		{"2006-01-02 15:04:05 -0700 -0700", "2026-12-02 06:20:19.123456789 +0100 +0200", []ZoneField{{Token: "+0100", Layout: "-0700", Numeric: true, Offset: 3600}, {Token: "+0200", Layout: "-0700", Numeric: true, Offset: 7200}}},
	} {
		got, matched, err := ParseZonedLayout(tc.layout, tc.source)
		if err != nil || !matched {
			t.Fatalf("%q: matched=%t, %v", tc.source, matched, err)
		}
		wantWall := time.Date(2026, 12, 2, 6, 20, 19, 123456789, time.UTC)
		if got.Time != wantWall || got.Kind != KindZoned || !reflect.DeepEqual(got.Fields, tc.fields) {
			t.Errorf("%q: %+v, want neutral wall %s and fields %+v", tc.source, got, wantWall, tc.fields)
		}
	}
}

func TestZonedLayoutNumericShapeDoesNotClaimFractionalZ(t *testing.T) {
	t.Parallel()
	raw, err := ParseDetailed("2026-12-02T06:20:19.123456789Z", time.UTC)
	if err != nil || raw.Time.Nanosecond() != 123456789 || len(raw.Fields) != 1 || raw.Fields[0].Token != "Z" || !raw.Fields[0].Numeric {
		t.Fatalf("fractional Z fallback: %+v, %v", raw, err)
	}
	for _, source := range []string{"Wed Dec  2 06:61:19 EST 2026", "Wed Feb 30 06:20:19 EST 2026", "Wed Dec  2 06:20:19 EST 2026 extra"} {
		if _, _, err := ParseZonedLayout(time.UnixDate, source); err == nil {
			t.Errorf("invalid source accepted: %q", source)
		}
	}
}
