package wallcron

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron/internal/tzmanifest"
)

// TestHorizonDaysIsFullGregorianCycle guards the search window
// against deriving it from time.Time.Sub, whose time.Duration result
// saturates at roughly 292 years: subtracting dates 400 years apart
// yields 106751 days, not a full Gregorian cycle. Any 400 consecutive
// years contain exactly 97 leap days, so the horizon is 146097 days
// regardless of the reference date.
func TestHorizonDaysIsFullGregorianCycle(t *testing.T) {
	if horizonDays != 146097 {
		t.Fatalf("horizonDays = %d, want 146097 (400*365+97 leap days); "+
			"106751 would mean the horizon was derived from a saturating time.Duration", horizonDays)
	}
	for _, start := range []struct{ year, month int }{
		{2000, 1},
		{2026, 12},
		{2097, 3},
		{2400, 2},
	} {
		days := 0
		year, month := start.year, start.month
		for range 400 * 12 {
			days += daysInMonth(year, month)
			month++
			if month > 12 {
				month = 1
				year++
			}
		}
		if days != horizonDays {
			t.Errorf("days in 400 years from %04d-%02d = %d, want horizonDays %d",
				start.year, start.month, days, horizonDays)
		}
	}
}

// TestNextWithinHorizonEndpointIsInclusive pins the inclusive horizon
// bound: an occurrence exactly the horizon after the anchor date is
// found, and one day less of horizon misses it. Mutating the loop bound
// from <= to < must fail here.
func TestNextWithinHorizonEndpointIsInclusive(t *testing.T) {
	schedule, err := Parse("0 0 8 1 *", "UTC")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	anchor := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	want := time.Date(2026, time.January, 8, 0, 0, 0, 0, time.UTC)
	if got := schedule.nextWithin(anchor, 7); !got.Equal(want) {
		t.Errorf("nextWithin(horizon 7) = %v, want endpoint %v", got, want)
	}
	if got := schedule.nextWithin(anchor, 6); !got.IsZero() {
		t.Errorf("nextWithin(horizon 6) = %v, want zero", got)
	}
	// Both-folds schedules start one date earlier; the endpoint is
	// still the anchor date plus the horizon.
	bothFolds, err := Parse("0 * 8 1 *", "UTC")
	if err != nil {
		t.Fatalf("Parse both-folds: %v", err)
	}
	if got := bothFolds.nextWithin(anchor, 7); !got.Equal(want) {
		t.Errorf("both-folds nextWithin(horizon 7) = %v, want endpoint %v", got, want)
	}
	if got := bothFolds.nextWithin(anchor, 6); !got.IsZero() {
		t.Errorf("both-folds nextWithin(horizon 6) = %v, want zero", got)
	}
}

func TestNextWithinHorizonAcrossSkippedMonth(t *testing.T) {
	schedule, err := Parse("0 0 1 MAR *", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	// Skipping February must still count all 28 days toward the horizon.
	anchor := time.Date(2026, time.January, 31, 0, 0, 0, 0, time.UTC)
	want := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	if got := schedule.nextWithin(anchor, 29); !got.Equal(want) {
		t.Errorf("nextWithin(horizon 29) = %v, want endpoint %v", got, want)
	}
	if got := schedule.nextWithin(anchor, 28); !got.IsZero() {
		t.Errorf("nextWithin(horizon 28) = %v, want zero", got)
	}
}

// TestPrevWithinHorizonEndpointIsInclusive mirrors the Next endpoint
// pin in reverse.
func TestPrevWithinHorizonEndpointIsInclusive(t *testing.T) {
	schedule, err := Parse("0 0 1 1 *", "UTC")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	anchor := time.Date(2026, time.January, 8, 0, 0, 0, 0, time.UTC)
	want := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	if got := schedule.prevWithin(anchor, 7); !got.Equal(want) {
		t.Errorf("prevWithin(horizon 7) = %v, want endpoint %v", got, want)
	}
	if got := schedule.prevWithin(anchor, 6); !got.IsZero() {
		t.Errorf("prevWithin(horizon 6) = %v, want zero", got)
	}
	bothFolds, err := Parse("0 * 1 1 *", "UTC")
	if err != nil {
		t.Fatalf("Parse both-folds: %v", err)
	}
	// Hourly on the endpoint date: latest is 23:00 that date.
	hourlyWant := time.Date(2026, time.January, 1, 23, 0, 0, 0, time.UTC)
	if got := bothFolds.prevWithin(anchor, 7); !got.Equal(hourlyWant) {
		t.Errorf("both-folds prevWithin(horizon 7) = %v, want %v", got, hourlyWant)
	}
	if got := bothFolds.prevWithin(anchor, 6); !got.IsZero() {
		t.Errorf("both-folds prevWithin(horizon 6) = %v, want zero", got)
	}
	// Horizon through month skips: Mar 1 minus 59 days is Jan 1.
	march := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	if got := schedule.prevWithin(march, 59); !got.Equal(want) {
		t.Errorf("prevWithin(march, horizon 59) = %v, want endpoint %v", got, want)
	}
	if got := schedule.prevWithin(march, 58); !got.IsZero() {
		t.Errorf("prevWithin(march, horizon 58) = %v, want zero", got)
	}
}

// TestWithinHorizonReferenceIsLocalDate pins the horizon reference to
// the anchor's local date, not its UTC date. The anchor is
// 2027-01-01 00:01 in Kolkata but 2026-12-31 in UTC, so the
// January 1 occurrence is seven wall dates before a January 8 local
// anchor and the January 8 occurrence seven after a January 1 local
// anchor; a UTC reference shifts both endpoints by a day.
func TestWithinHorizonReferenceIsLocalDate(t *testing.T) {
	prev, err := Parse("0 0 1 JAN *", "Asia/Kolkata")
	if err != nil {
		t.Fatalf("Parse prev: %v", err)
	}
	// Local 2027-01-08 00:01; January 1 is seven wall dates earlier.
	anchor := time.Date(2027, time.January, 7, 18, 31, 0, 0, time.UTC)
	want := time.Date(2026, time.December, 31, 18, 30, 0, 0, time.UTC)
	if got := prev.prevWithin(anchor, 7); !got.Equal(want) {
		t.Errorf("prevWithin(horizon 7) = %v, want endpoint %v", got, want)
	}
	if got := prev.prevWithin(anchor, 6); !got.IsZero() {
		t.Errorf("prevWithin(horizon 6) = %v, want zero", got)
	}
	next, err := Parse("0 0 8 JAN *", "Asia/Kolkata")
	if err != nil {
		t.Fatalf("Parse next: %v", err)
	}
	// Local 2027-01-01 00:01; January 8 is seven wall dates later.
	anchor = time.Date(2026, time.December, 31, 18, 31, 0, 0, time.UTC)
	want = time.Date(2027, time.January, 7, 18, 30, 0, 0, time.UTC)
	if got := next.nextWithin(anchor, 7); !got.Equal(want) {
		t.Errorf("nextWithin(horizon 7) = %v, want endpoint %v", got, want)
	}
	if got := next.nextWithin(anchor, 6); !got.IsZero() {
		t.Errorf("nextWithin(horizon 6) = %v, want zero", got)
	}
}

// TestPrevDateExhaustedBound pins the 48h early-exit bound at its
// exact boundary: a date whose latest possible candidate instant
// (dayStart+48h, exclusive) is at or before best is exhausted, one
// nanosecond later is not.
func TestPrevDateExhaustedBound(t *testing.T) {
	dayStart := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	if !prevDateExhausted(dayStart, dayStart.Add(48*time.Hour)) {
		t.Errorf("prevDateExhausted at exactly dayStart+48h = false, want true")
	}
	if prevDateExhausted(dayStart, dayStart.Add(48*time.Hour-time.Nanosecond)) {
		t.Errorf("prevDateExhausted 1ns before dayStart+48h = true, want false")
	}
}

// TestTimezoneIndexCollisionDetection pins the lowercase index builder:
// names folding to the same lowercase form may merge only when they
// denote the same canonical zone; a collision denoting two zones is a
// generated-data error and panics instead of silently picking one.
func TestTimezoneIndexCollisionDetection(t *testing.T) {
	index := mustBuildTimezoneIndex(
		[]string{"America/New_York", "UTC"},
		map[string]string{"US/Eastern": "America/New_York", "Etc/UTC": "UTC"},
	)
	for lower, want := range map[string]string{
		"america/new_york": "America/New_York",
		"us/eastern":       "America/New_York",
		"utc":              "UTC",
		"etc/utc":          "UTC",
	} {
		if got := index[lower]; got != want {
			t.Errorf("index[%q] = %q, want %q", lower, got, want)
		}
	}
	// Same lowercase form, same canonical zone: merges.
	index = mustBuildTimezoneIndex(
		[]string{"UTC"},
		map[string]string{"utc": "UTC"},
	)
	if got := index["utc"]; got != "UTC" {
		t.Errorf("merged index[utc] = %q, want UTC", got)
	}
	// Same lowercase form, different canonical zones: panics, whether
	// the collision is canonical against alias or alias against alias.
	for _, build := range []func() map[string]string{
		func() map[string]string {
			return mustBuildTimezoneIndex(
				[]string{"America/New_York"},
				map[string]string{"america/new_york": "America/Chicago"},
			)
		},
		func() map[string]string {
			return mustBuildTimezoneIndex(
				nil,
				map[string]string{"US/Eastern": "America/New_York", "us/eastern": "America/Chicago"},
			)
		},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("mustBuildTimezoneIndex with lowercase collision did not panic")
				}
			}()
			build()
		}()
	}
}

type timezoneManifest = tzmanifest.Manifest

// decodeTimezoneManifest uses the shared strict decoder and catalog
// invariants, the same validation tables-only regeneration applies.
func decodeTimezoneManifest(contents []byte) (timezoneManifest, error) {
	return tzmanifest.Parse(contents)
}

func loadTimezoneManifest(t *testing.T) timezoneManifest {
	t.Helper()
	contents, err := os.ReadFile("data/timezones.json")
	if err != nil {
		t.Fatalf("read timezone manifest: %v", err)
	}
	manifest, err := decodeTimezoneManifest(contents)
	if err != nil {
		t.Fatalf("parse timezone manifest: %v", err)
	}
	return manifest
}

// TestTimezoneManifestStrictDecoding pins the manifest strictness.
func TestTimezoneManifestStrictDecoding(t *testing.T) {
	if tzmanifest.MaxTimezoneLength != MaxTimezoneLength {
		t.Fatalf("tzmanifest.MaxTimezoneLength = %d, MaxTimezoneLength = %d; keep them in sync",
			tzmanifest.MaxTimezoneLength, MaxTimezoneLength)
	}
	valid := `{"version":"2026f","profile":{"source":"s","files":["africa"],"excludedFiles":["backzone"],"zic":"z","notes":"n"},` +
		`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"],"aliases":[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]}`
	if _, err := decodeTimezoneManifest([]byte(valid)); err != nil {
		t.Fatalf("decodeTimezoneManifest(valid): %v", err)
	}
	mutate := func(old, replacement string) string {
		return strings.Replace(valid, old, replacement, 1)
	}
	for name, contents := range map[string]string{
		"unknown field":       mutate(`"version":"2026f"`, `"version":"2026f","status":"deferred"`),
		"unknown profile":     mutate(`"source":"s"`, `"source":"s","status":"deferred"`),
		"duplicate field":     mutate(`"version":"2026f"`, `"version":"2026f","version":"2026f"`),
		"case-variant field":  mutate(`"version":"2026f"`, `"Version":"2026f"`),
		"case-variant nested": mutate(`"source":"s"`, `"Source":"s"`),
		"trailing brace":      valid + `}`,
		"trailing value":      valid + ` {"version":"2026f"}`,
		"alias pair short":    mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra"]`),
		"alias pair long":     mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","Africa/Abidjan","extra"]`),
		"null alias pair":     mutate(`["Africa/Accra","Africa/Abidjan"]`, `null`),
		"top-level null":      `null`,
		// Semantic cases mutate an otherwise valid manifest, so each
		// one isolates the guard it pins.
		"null version":            mutate(`"version":"2026f"`, `"version":null`),
		"empty version":           mutate(`"version":"2026f"`, `"version":""`),
		"missing version":         mutate(`"version":"2026f",`, ``),
		"null canonical":          mutate(`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"]`, `"canonical":null`),
		"empty canonical":         mutate(`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"]`, `"canonical":[]`),
		"missing canonical":       mutate(`"canonical":["Africa/Abidjan","Asia/Kolkata","UTC"],`, ``),
		"null canonical element":  mutate(`"canonical":["Africa/Abidjan"`, `"canonical":[null,"Africa/Abidjan"`),
		"empty canonical element": mutate(`"canonical":["Africa/Abidjan"`, `"canonical":["","Africa/Abidjan"`),
		"null alias name":         mutate(`["Africa/Accra","Africa/Abidjan"]`, `[null,"Africa/Abidjan"]`),
		"null alias target":       mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra",null]`),
		"null alias elements":     mutate(`["Africa/Accra","Africa/Abidjan"]`, `[null,null]`),
		"empty alias name":        mutate(`["Africa/Accra","Africa/Abidjan"]`, `["","Africa/Abidjan"]`),
		"empty alias target":      mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra",""]`),
		"null profile":            mutate(`"profile":{"source":"s","files":["africa"],"excludedFiles":["backzone"],"zic":"z","notes":"n"}`, `"profile":null`),
		"null profile source":     mutate(`"source":"s"`, `"source":null`),
		"empty profile source":    mutate(`"source":"s"`, `"source":""`),
		"null profile zic":        mutate(`"zic":"z"`, `"zic":null`),
		"empty profile zic":       mutate(`"zic":"z"`, `"zic":""`),
		"null profile notes":      mutate(`"notes":"n"`, `"notes":null`),
		"empty profile notes":     mutate(`"notes":"n"`, `"notes":""`),
		"null profile file":       mutate(`"files":["africa"]`, `"files":[null]`),
		"empty profile file":      mutate(`"files":["africa"]`, `"files":[""]`),
		"null excluded file":      mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":[null]`),
		"empty excluded file":     mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":[""]`),
		"duplicate canonical":     mutate(`"Africa/Abidjan","Asia/Kolkata"`, `"Africa/Abidjan","Africa/Abidjan","Asia/Kolkata"`),
		"unknown alias target":    mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","Africa/Missing"]`),
		"alias to alias target":   mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","Asia/Calcutta"]`),
		"whitespace alias target": mutate(`["Africa/Accra","Africa/Abidjan"]`, `["Africa/Accra","   "]`),
		"empty aliases":           mutate(`"aliases":[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]`, `"aliases":[]`),
		"null aliases":            mutate(`"aliases":[["Africa/Accra","Africa/Abidjan"],["Asia/Calcutta","Asia/Kolkata"]]`, `"aliases":null`),
		"empty files":             mutate(`"files":["africa"]`, `"files":[]`),
		"null files":              mutate(`"files":["africa"]`, `"files":null`),
		"empty excluded files":    mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":[]`),
		"null excluded files":     mutate(`"excludedFiles":["backzone"]`, `"excludedFiles":null`),
	} {
		if _, err := decodeTimezoneManifest([]byte(contents)); err == nil {
			t.Errorf("decodeTimezoneManifest with %s succeeded, want error", name)
		}
	}
}

// TestTimezoneTablesMatchManifest pins the generated tables and the
// catalog version to data/timezones.json exactly, so regenerating the
// manifest without the tables (or the reverse) fails here instead of
// silently dropping zones from resolution. Exact counts: a regeneration
// that drops zones or changes the catalog profile must update them
// deliberately, not slip through.
func TestTimezoneTablesMatchManifest(t *testing.T) {
	manifest := loadTimezoneManifest(t)
	if manifest.Version != timezoneCatalogVersion {
		t.Errorf("manifest version %q, catalog version %q", manifest.Version, timezoneCatalogVersion)
	}
	wantProfileFiles := []string{
		"africa", "antarctica", "asia", "australasia", "europe",
		"northamerica", "southamerica", "etcetera", "backward", "factory",
	}
	if !slices.Equal(manifest.Profile.Files, wantProfileFiles) ||
		!slices.Equal(manifest.Profile.ExcludedFiles, []string{"backzone"}) ||
		manifest.Profile.Source == "" || manifest.Profile.Zic == "" || manifest.Profile.Notes == "" {
		t.Errorf("manifest profile = %+v, want backward included, backzone excluded, provenance recorded", manifest.Profile)
	}
	if len(manifest.Canonical) != 343 {
		t.Errorf("manifest has %d canonical zones, want 343 (tzdata %s, catalog profile)",
			len(manifest.Canonical), manifest.Version)
	}
	if len(manifest.Aliases) != 254 {
		t.Errorf("manifest has %d aliases, want 254 (tzdata %s, catalog profile)",
			len(manifest.Aliases), manifest.Version)
	}
	if !slices.Equal(timezoneCanonicalNames, manifest.Canonical) {
		t.Errorf("timezoneCanonicalNames has %d names, manifest has %d; regenerate with internal/tzgen",
			len(timezoneCanonicalNames), len(manifest.Canonical))
	}
	if len(timezoneAliases) != len(manifest.Aliases) {
		t.Errorf("timezoneAliases has %d entries, manifest has %d", len(timezoneAliases), len(manifest.Aliases))
	}
	for _, pair := range manifest.Aliases {
		if got := timezoneAliases[pair[0]]; got != pair[1] {
			t.Errorf("timezoneAliases[%q] = %q, manifest says %q", pair[0], got, pair[1])
		}
	}
}

// TestCatalogNamesResolve pins catalog authority from the inside: every
// manifest canonical name resolves to itself and every alias to its
// claimed canonical name, in manifest, lowercase and uppercase
// spellings, through CanonicalTimezone (which never consults runtime
// zoneinfo) and through Parse when the runtime can load the zone.
func TestCatalogNamesResolve(t *testing.T) {
	manifest := loadTimezoneManifest(t)
	check := func(name, stored string) {
		for _, spelling := range []string{name, lowerASCII(name), upperASCII(name)} {
			got, err := CanonicalTimezone(spelling)
			if err != nil {
				t.Errorf("CanonicalTimezone(%q): %v", spelling, err)
				continue
			}
			if got != stored {
				t.Errorf("CanonicalTimezone(%q) = %q, want %q", spelling, got, stored)
			}
		}
		schedule, err := Parse("@daily", name)
		if err != nil {
			// A runtime without zoneinfo data cannot load catalog
			// zones; that is ErrTimezoneUnavailable, not a catalog
			// defect. Any other error is a failure.
			if !errors.Is(err, ErrTimezoneUnavailable) {
				t.Errorf("Parse manifest timezone %q: %v", name, err)
			}
			return
		}
		if got := schedule.Timezone(); got != stored {
			t.Errorf("manifest timezone %q stored as %q, want %q", name, got, stored)
		}
	}
	for _, zone := range manifest.Canonical {
		check(zone, zone)
	}
	for _, pair := range manifest.Aliases {
		check(pair[0], pair[1])
	}
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

func upperASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - ('a' - 'A')
		}
	}
	return string(b)
}

// TestTimezoneUnavailableSentinel simulates a runtime database that
// cannot load a catalog zone: CanonicalTimezone and package-level
// Canonical still resolve identity (catalog only), while Parse fails
// with exactly ErrTimezoneUnavailable. Parse is clock-independent but
// runtime timezone availability dependent; identity is not.
func TestTimezoneUnavailableSentinel(t *testing.T) {
	original := loadLocation
	loads := 0
	loadLocation = func(_ string) (*time.Location, error) {
		loads++
		return nil, errors.New("simulated missing zoneinfo")
	}
	defer func() { loadLocation = original }()

	if got, err := CanonicalTimezone("america/new_york"); err != nil || got != "America/New_York" {
		t.Errorf("CanonicalTimezone with unavailable runtime data = (%q, %v), want (America/New_York, nil)", got, err)
	}
	// Timezones is catalog only too: the full canonical listing is
	// returned even though no listed name could be loaded right now.
	if zones := Timezones(); len(zones) != 343 || zones[0] != "Africa/Abidjan" || zones[len(zones)-1] != "UTC" {
		t.Errorf("Timezones with unavailable runtime data = %d names, want the 343-name catalog", len(zones))
	}
	wantCanonical := "wc1:0 9 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31:star " +
		"1,2,3,4,5,6,7,8,9,10,11,12 0,1,2,3,4,5,6:star first-fold @ America/New_York"
	if got, err := Canonical("0 9 * * *", "us/eastern"); err != nil || got != wantCanonical {
		t.Errorf("Canonical with unavailable runtime data = (%q, %v), want catalog-only identity", got, err)
	}
	// Catalog-only operations must not even attempt a runtime
	// lookup, ignored failure included.
	if loads != 0 {
		t.Errorf("catalog-only operations attempted %d runtime timezone loads, want 0", loads)
	}
	_, err := Parse("0 9 * * *", "America/New_York")
	if loads == 0 {
		t.Error("Parse attempted no runtime timezone load, want the loader seam exercised")
	}
	if !errors.Is(err, ErrTimezoneUnavailable) {
		t.Errorf("Parse with unavailable runtime data error = %v, want ErrTimezoneUnavailable", err)
	}
	for _, sentinel := range []error{ErrInvalidExpression, ErrInvalidTimezone, ErrNoOccurrence, ErrInvalidSchedule} {
		if errors.Is(err, sentinel) {
			t.Errorf("Parse unavailable error %v also wraps %v, want exactly one sentinel", err, sentinel)
		}
	}
	// Loading goes through ParseWithOptions, so it fails the same way and
	// leaves the receiver unchanged.
	var loaded Schedule
	loadErr := loaded.UnmarshalJSON([]byte(`{"expression":"0 9 * * *","timezone":"America/New_York"}`))
	if !errors.Is(loadErr, ErrTimezoneUnavailable) {
		t.Errorf("UnmarshalJSON unavailable error = %v, want ErrTimezoneUnavailable", loadErr)
	}
	for _, sentinel := range []error{ErrInvalidExpression, ErrInvalidTimezone, ErrNoOccurrence, ErrInvalidSchedule} {
		if errors.Is(loadErr, sentinel) {
			t.Errorf("UnmarshalJSON unavailable error %v also wraps %v, want exactly one sentinel", loadErr, sentinel)
		}
	}
	if loaded.location != nil {
		t.Errorf("failed UnmarshalJSON changed zero receiver to %v", &loaded)
	}
	if err := loaded.UnmarshalText([]byte("0 9 * * * @ America/New_York")); !errors.Is(err, ErrTimezoneUnavailable) {
		t.Errorf("UnmarshalText unavailable error = %v, want ErrTimezoneUnavailable", err)
	}
	if loaded.location != nil {
		t.Errorf("failed UnmarshalText changed zero receiver to %v", &loaded)
	}
}

// probingOffsetSegments is the pre-ZoneBounds reference implementation:
// probe the offset every 12h across the window and binary-search any
// interval whose endpoint offsets differ. It assumes at most one
// transition per 12h interval. The differential test compares
// production segments against it; a minute-sampled oracle decides any
// disagreement, so a future runtime dataset with closer transitions
// fails on the side that is actually wrong.
func probingOffsetSegments(dayStart time.Time, location *time.Location) []offsetSegment {
	probe := dayStart.Add(-24 * time.Hour)
	_, offset := probe.In(location).Zone()
	segments := []offsetSegment{{start: probe, offset: offset}}
	for delta := -12 * time.Hour; delta <= 48*time.Hour; delta += 12 * time.Hour {
		next := dayStart.Add(delta)
		_, nextOffset := next.In(location).Zone()
		if nextOffset != offset {
			lo, hi := probe.Unix(), next.Unix()
			for hi-lo > 1 {
				mid := lo + (hi-lo)/2
				if _, o := time.Unix(mid, 0).In(location).Zone(); o == offset {
					lo = mid
				} else {
					hi = mid
				}
			}
			segments = append(segments, offsetSegment{start: time.Unix(hi, 0).UTC(), offset: nextOffset})
		}
		probe, offset = next, nextOffset
	}
	return segments
}

func segmentsEqual(a, b []offsetSegment) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].start.Equal(b[i].start) || a[i].offset != b[i].offset {
			return false
		}
	}
	return true
}

// segmentsMatchOracle samples every minute of the window and checks the
// segment-implied offset against the runtime offset at that instant.
func segmentsMatchOracle(dayStart time.Time, location *time.Location, segments []offsetSegment) bool {
	start := dayStart.Add(-24 * time.Hour)
	end := dayStart.Add(48 * time.Hour)
	for instant := start; !instant.After(end); instant = instant.Add(time.Minute) {
		_, want := instant.In(location).Zone()
		got := segments[0].offset
		for _, segment := range segments {
			if !instant.Before(segment.start) {
				got = segment.offset
			}
		}
		if got != want {
			return false
		}
	}
	return true
}

// TestDayOffsetSegmentsDifferential is the ZoneBounds spike kept as a
// test: for every catalog zone, production segments must agree with
// 12h probing on every transition-adjacent date (transitions collected
// by walking ZoneBounds from 1800 to 2200) and on sampled historical
// and far-future dates. The oracle decides disagreements: production
// must match the oracle even where probing does not.
func TestDayOffsetSegmentsDifferential(t *testing.T) {
	manifest := loadTimezoneManifest(t)
	windows := 0
	for _, name := range manifest.Canonical {
		location, err := time.LoadLocation(name)
		if err != nil {
			// Runtime without zoneinfo data: catalog authority is
			// tested elsewhere; segment resolution needs rules.
			continue
		}
		var days []time.Time
		cursor := time.Date(1800, 1, 1, 0, 0, 0, 0, time.UTC)
		limit := time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)
		for cursor.Before(limit) {
			_, end := cursor.In(location).ZoneBounds()
			if end.IsZero() || !end.After(cursor) {
				break
			}
			day := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
			days = append(days, day.AddDate(0, 0, -1), day, day.AddDate(0, 0, 1))
			cursor = end
		}
		for _, year := range []int{1800, 1850, 1890, 1950, 2026, 2050, 2100, 2400, 2800} {
			for month := time.January; month <= time.December; month++ {
				days = append(days, time.Date(year, month, 15, 0, 0, 0, 0, time.UTC))
			}
		}
		for _, day := range days {
			windows++
			got := dayOffsetSegments(day, location)
			want := probingOffsetSegments(day, location)
			if segmentsEqual(got, want) {
				continue
			}
			if !segmentsMatchOracle(day, location, got) {
				t.Errorf("%s %s: production segments %v disagree with probing %v and fail the oracle",
					name, day.Format("2006-01-02"), got, want)
			} else if segmentsMatchOracle(day, location, want) {
				t.Errorf("%s %s: production segments %v and probing %v both match the oracle but differ",
					name, day.Format("2006-01-02"), got, want)
			}
			// Otherwise probing is wrong (closer transitions than
			// its 12h assumption) and production is right.
		}
	}
	if windows == 0 {
		t.Fatalf("no windows checked; runtime timezone data unavailable?")
	}
	t.Logf("checked %d windows across %d catalog zones", windows, len(manifest.Canonical))
}

// TestDayOffsetSegmentsSentinel pins the runtime-data sentinel: zones
// without a POSIX tail end explicit transitions at a zone whose end
// equals its start (Africa/Cairo, 2040-12-31). Segment resolution must
// terminate there and keep the last offset, including far past it.
func TestDayOffsetSegmentsSentinel(t *testing.T) {
	location, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skipf("Africa/Cairo unavailable: %v", err)
	}
	for _, day := range []time.Time{
		time.Date(2040, 12, 30, 0, 0, 0, 0, time.UTC),
		time.Date(2040, 12, 31, 0, 0, 0, 0, time.UTC),
		time.Date(2400, 6, 15, 0, 0, 0, 0, time.UTC),
	} {
		segments := dayOffsetSegments(day, location)
		if len(segments) == 0 {
			t.Fatalf("%s: no segments", day.Format("2006-01-02"))
		}
		if !segmentsMatchOracle(day, location, segments) {
			t.Errorf("%s: segments %v fail the oracle", day.Format("2006-01-02"), segments)
		}
	}
}

// TestIsZeroPartialConstruction pins every IsZero term: a Schedule
// missing any constructed part is invalid, even though only the zero
// value is reachable through the public API.
func TestIsZeroPartialConstruction(t *testing.T) {
	valid, err := Parse("0 9 * * *", "UTC")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if valid.IsZero() {
		t.Fatalf("parsed schedule IsZero = true, want false")
	}
	partials := map[string]func(*Schedule){
		"no location":   func(s *Schedule) { s.location = nil },
		"short fields":  func(s *Schedule) { s.fields = s.fields[:len(s.fields)-1] },
		"no expression": func(s *Schedule) { s.expression = "" },
		"no timezone":   func(s *Schedule) { s.timezone = "" },
		"no canonical":  func(s *Schedule) { s.canonical = "" },
	}
	for name, breakIt := range partials {
		partial := *valid
		breakIt(&partial)
		if !partial.IsZero() {
			t.Errorf("%s: IsZero = false, want true", name)
		}
	}
}
