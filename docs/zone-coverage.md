# Abbreviation table coverage and provenance

The table covers the alphabetic spellings printed by the reviewed Go 1.27.4
`zoneinfo.zip` across all 597 names in `ianaZoneNames`, for every interval
intersecting `[2026-01-01T00:00:00Z, 2027-01-01T00:00:00Z)`. That inventory
contains 48 spellings and 54 spelling/offset pairs. Its archive SHA-256 is
`b2d18a7c8fa8142097a48c99609fb3c92db5ee98bc740294e57eab8ae9f94779`.

The review covers that time window and those zones. Historical names,
custom names and other positions in a date string may be unsupported.
Numeric tzdata names such as `+03` use numeric-offset parsing.

## Fixed offsets

The review on 2026-12-02 checked these ten additions against the linked
IANA tzdb sources. Existing definitions and ambiguity notes stayed the same.

| Spelling / table key | Fixed offset | Meaning | Representative zone | Source |
|---|---|---|---|---|
| MSK | +03:00 | Moscow Time | Europe/Moscow | [europe](https://data.iana.org/time-zones/tzdb-2026b/europe) |
| SAST | +02:00 | South Africa Standard Time | Africa/Johannesburg | [africa](https://data.iana.org/time-zones/tzdb-2026b/africa) |
| WIB | +07:00 | Western Indonesia Time | Asia/Jakarta | [asia](https://data.iana.org/time-zones/tzdb/asia) |
| WITA | +08:00 | Central Indonesia Time | Asia/Makassar | [asia](https://data.iana.org/time-zones/tzdb/asia) |
| WIT | +09:00 | Eastern Indonesia Time | Asia/Jayapura | [asia](https://data.iana.org/time-zones/tzdb/asia) |
| WAT | +01:00 | West Africa Time | Africa/Lagos | [africa](https://data.iana.org/time-zones/tzdb-2026b/africa) |
| CAT | +02:00 | Central Africa Time | Africa/Maputo | [africa](https://data.iana.org/time-zones/tzdb-2026b/africa) |
| IDT | +03:00 | Israel Daylight Time | Asia/Jerusalem, `I%sT` with the Zion daylight rule | [asia](https://data.iana.org/time-zones/tzdb/asia) |
| HDT | -09:00 | Hawaii-Aleutian Daylight Time | America/Adak, `H%sT` with the US daylight rule | [northamerica](https://data.iana.org/time-zones/tzdb/northamerica) |
| ChST / CHST | +10:00 | Chamorro Standard Time | Pacific/Guam | [australasia](https://data.iana.org/time-zones/tzdb/australasia) |

The review found no other geographic meanings for these ten names, so
their ambiguity notes are empty. Other meanings may still exist. IANA
documents historical offset changes for MSK and SAST, including a historical
South Africa Summer Time label. Fixed abbreviations keep the same offset
across dates. The test table marks alternate offsets for CDT, CST, IST and
PST and retains their primary definitions and ambiguity notes.

## Testing the table

`zone_coverage_test.go` keeps the reviewed observations inline, including raw
`ChST` spelling, representative zones, and independent primary-offset
expectations. Ordinary tests use this data without enumerating installed
tzdata. They check table membership, UnixDate and no-weekday fallback parsing,
canonical output round trips, and trailing `tz` source/target usage.

Only the archive test checks for changes in the installed tzdata. Run it
from the repository root with the archive you want to check.

```sh
DTMATE_TZDATA_ARCHIVE="$(go env GOROOT)/lib/time/zoneinfo.zip" \
  go test -count=1 -run '^TestZoneCoverageArchive$' -v .
```

Run it after a Go toolchain or tzdata update, a deliberate inventory-window
change, or a `zone_names.go` regeneration. The test reads the selected ZIP
entries directly with `time.LoadLocationFromTZData`, walks all intersecting
zone intervals, and logs the archive path, hash, window, zone count, and
numeric-name interval count. It skips when `DTMATE_TZDATA_ARCHIVE` is unset.
A bad path or an unreadable or invalid archive fails the test.

Review failures against authoritative timezone sources. Add a missing
definition only after choosing its primary meaning. Record new raw
spelling/offset pairs, representative zones, independent primary expectations,
and explicit alternate markers in `reviewed2026Zones`. Update the provenance
and archive hash here and in the test comment when accepting a new inventory.
Preserve existing primary meanings unless a change is separately approved.
Removals are logged for review and never automatically remove table entries.
No test rewrites or approves its own expectations.

## Example on a UTC host

```console
$ dtmate tz "Wed Dec  2 06:20:19 MSK 2026" UTC
2026-12-02 03:20:19 +0000 UTC
```
