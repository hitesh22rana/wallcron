package wallcron_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

// The Next shape matches robfig/cron's Schedule interface
// (Next(time.Time) time.Time), so a *Schedule can be used where that
// interface is required. No gocron compatibility is claimed.
var _ interface{ Next(time.Time) time.Time } = (*wallcron.Schedule)(nil)

func TestScheduleAccessors(t *testing.T) {
	schedule, err := wallcron.Parse("  30   9 * * mon-fri ", "asia/kolkata")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got, want := schedule.Expression(), "30 9 * * mon-fri"; got != want {
		t.Errorf("Expression() = %q, want %q (token spelling preserved)", got, want)
	}
	if got, want := schedule.Timezone(), "Asia/Kolkata"; got != want {
		t.Errorf("Timezone() = %q, want %q", got, want)
	}
	if got := schedule.Location(); got == nil || got.String() != "Asia/Kolkata" {
		t.Errorf("Location() = %v, want Asia/Kolkata", got)
	}
	if got, want := schedule.String(), "30 9 * * mon-fri @ Asia/Kolkata"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	if got := schedule.Canonical(); !strings.HasPrefix(got, "wc1:") || !strings.HasSuffix(got, " @ Asia/Kolkata") {
		t.Errorf("Canonical() = %q, want wc1: prefix and canonical timezone suffix", got)
	}
	descriptor, err := wallcron.Parse("@daily", "")
	if err != nil {
		t.Fatalf("Parse descriptor: %v", err)
	}
	if got := descriptor.Expression(); got != "@daily" {
		t.Errorf("descriptor Expression() = %q, want @daily preserved", got)
	}
	if got := descriptor.Timezone(); got != wallcron.DefaultTimezone {
		t.Errorf("descriptor Timezone() = %q, want %q", got, wallcron.DefaultTimezone)
	}
}

// TestZeroAndNilSchedulePanic pins the invalid zero value: the
// methods with no error channel panic on a nil or zero receiver,
// because a lying zero return would silently disable a job. The
// error-returning and total methods are pinned separately below, and
// the unmarshal methods populate a zero receiver (pinned in
// serialize_test.go).
func TestZeroAndNilSchedulePanic(t *testing.T) {
	valid, err := wallcron.Parse("0 9 * * *", "UTC")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if valid.Equal(nil) {
		t.Errorf("Equal(nil) = true, want false")
	}
	if !valid.Equal(valid) { //nolint:gocritic // reflexivity is the assertion
		t.Errorf("Equal(self) = false, want true")
	}
	after := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var nilSchedule *wallcron.Schedule
	zero := &wallcron.Schedule{}
	for _, schedule := range []*wallcron.Schedule{nilSchedule, zero} {
		methods := map[string]func(){
			"Next":       func() { _ = schedule.Next(after) },
			"Prev":       func() { _ = schedule.Prev(after) },
			"NextN":      func() { _ = schedule.NextN(after, 3) },
			"Between":    func() { _ = schedule.Between(after, after.Add(time.Hour)) },
			"Matches":    func() { _ = schedule.Matches(after) },
			"Expression": func() { _ = schedule.Expression() },
			"Timezone":   func() { _ = schedule.Timezone() },
			"Location":   func() { _ = schedule.Location() },
			"Canonical":  func() { _ = schedule.Canonical() },
			"Options":    func() { _ = schedule.Options() },
			"Fields":     func() { _ = schedule.Fields() },
		}
		for name, call := range methods {
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("%s on nil/zero Schedule did not panic", name)
					}
				}()
				call()
			}()
		}
	}
}

// TestInvalidScheduleBoundary pins the non-panicking surface for a
// nil or zero Schedule, the state a missing JSON field, a failed
// pointer load, an optional config value or a map lookup produces:
// IsZero detects it, ValidateAt and the marshal methods return
// ErrInvalidSchedule, and String and Equal are total.
func TestInvalidScheduleBoundary(t *testing.T) {
	valid, err := wallcron.Parse("0 9 * * *", "UTC")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	impossible, err := wallcron.Parse("0 0 30 2 *", "UTC")
	if err != nil {
		t.Fatalf("Parse impossible: %v", err)
	}
	if valid.IsZero() || impossible.IsZero() {
		t.Errorf("IsZero on parsed schedules = true, want false (impossible is still constructed)")
	}
	after := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var nilSchedule *wallcron.Schedule
	zero := &wallcron.Schedule{}
	for name, schedule := range map[string]*wallcron.Schedule{"nil": nilSchedule, "zero": zero} {
		if !schedule.IsZero() {
			t.Errorf("%s IsZero = false, want true", name)
		}
		assertExactlyOneSentinel(t, schedule.ValidateAt(after), wallcron.ErrInvalidSchedule)
		if got, want := schedule.String(), "wallcron: invalid schedule"; got != want {
			t.Errorf("%s String = %q, want %q", name, got, want)
		}
		if schedule.Equal(valid) || valid.Equal(schedule) {
			t.Errorf("%s Equal(valid) = true, want false both ways", name)
		}
	}
	if !nilSchedule.Equal(zero) || !zero.Equal(nilSchedule) || !zero.Equal(&wallcron.Schedule{}) || !nilSchedule.Equal(nil) {
		t.Errorf("invalid schedules should be Equal to each other")
	}
	for name, marshal := range map[string]func() ([]byte, error){
		"MarshalJSON": func() ([]byte, error) { return wallcron.Schedule{}.MarshalJSON() },
		"MarshalText": func() ([]byte, error) { return wallcron.Schedule{}.MarshalText() },
	} {
		data, err := marshal()
		if data != nil || !errors.Is(err, wallcron.ErrInvalidSchedule) {
			t.Errorf("%s on zero Schedule = %q, %v, want nil, ErrInvalidSchedule", name, data, err)
		}
	}
	if got, want := wallcron.ErrInvalidSchedule.Error(), "wallcron: invalid schedule"; got != want {
		t.Errorf("ErrInvalidSchedule message = %q, want %q", got, want)
	}
	// The invalid String form must not load back as a schedule.
	var loaded wallcron.Schedule
	if err := loaded.UnmarshalText([]byte(nilSchedule.String())); err == nil {
		t.Errorf("UnmarshalText(invalid String) succeeded, want error")
	}
	if !loaded.IsZero() {
		t.Errorf("failed load left receiver non-zero: %v", &loaded)
	}
}

// TestEqualAndCanonicalAgreement: Equal is canonical-string equality,
// and the package-level Canonical agrees with the method.
func TestEqualAndCanonicalAgreement(t *testing.T) {
	a, err := wallcron.Parse("@daily", "Etc/UTC")
	if err != nil {
		t.Fatalf("Parse a: %v", err)
	}
	b, err := wallcron.Parse("0 0 * * *", "UTC")
	if err != nil {
		t.Fatalf("Parse b: %v", err)
	}
	if !a.Equal(b) || !b.Equal(a) {
		t.Errorf("@daily Etc/UTC and 0 0 * * * UTC should be Equal")
	}
	canonical, err := wallcron.Canonical("@daily", "Etc/UTC")
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}
	if canonical != a.Canonical() {
		t.Errorf("package Canonical = %q, method = %q", canonical, a.Canonical())
	}
	other, err := wallcron.Parse("0 0 * * *", "Europe/Paris")
	if err != nil {
		t.Fatalf("Parse other: %v", err)
	}
	if a.Equal(other) {
		t.Errorf("UTC and Europe/Paris schedules should not be Equal (identity by catalog name, not rules)")
	}
	berlin, err := wallcron.Parse("0 0 * * *", "Europe/Berlin")
	if err != nil {
		t.Fatalf("Parse berlin: %v", err)
	}
	if other.Equal(berlin) {
		t.Errorf("Europe/Paris and Europe/Berlin should compare distinct even with identical current rules")
	}
}

// TestUTCFoldModeEqualityException pins the one fold-mode collapse:
// "0 * * * *" (star hour, both folds) and "0 0-23 * * *" (fixed hour,
// first fold) compare equal in UTC, which never folds, and distinct in
// Asia/Kolkata (no current DST) and America/New_York (folds). The fold
// mode is part of the rule outside UTC whether or not the zone folds a
// selected wall time.
func TestUTCFoldModeEqualityException(t *testing.T) {
	for _, tc := range []struct {
		timezone string
		equal    bool
	}{
		{"UTC", true},
		{"Etc/UTC", true},
		{"Asia/Kolkata", false},
		{"America/New_York", false},
	} {
		a, err := wallcron.Parse("0 * * * *", tc.timezone)
		if err != nil {
			t.Fatalf("Parse star %s: %v", tc.timezone, err)
		}
		b, err := wallcron.Parse("0 0-23 * * *", tc.timezone)
		if err != nil {
			t.Fatalf("Parse fixed %s: %v", tc.timezone, err)
		}
		if got := a.Equal(b); got != tc.equal {
			t.Errorf("Equal(0 * * * *, 0 0-23 * * *) in %s = %v, want %v (canonical %q vs %q)",
				tc.timezone, got, tc.equal, a.Canonical(), b.Canonical())
		}
	}
}

// TestImpossiblePredicateCollapse pins the calendar-impossible
// reduction: a day predicate matching no date reduces to a single empty
// form per canonical timezone regardless of minute, hour, fold mode and gap policy,
// while an all-gap satisfiable predicate is retained and compares
// distinct from the empty form and from other predicates.
func TestImpossiblePredicateCollapse(t *testing.T) {
	impossible := []string{
		"0 0 30 2 *",
		"30 1 31 4 *",
		"* * 31 4 *",
		"*/5 0-23 30 2 */2",
		"0 0 31 6 *",
	}
	var canonical string
	for _, expression := range impossible {
		got, err := wallcron.Canonical(expression, "Asia/Kolkata")
		if err != nil {
			t.Fatalf("Canonical(%q): %v", expression, err)
		}
		if canonical == "" {
			canonical = got
		} else if got != canonical {
			t.Errorf("Canonical(%q) = %q, want the single empty form %q", expression, got, canonical)
		}
	}
	if want := "wc1:never @ Asia/Kolkata"; canonical != want {
		t.Errorf("impossible canonical = %q, want %q", canonical, want)
	}
	// Per canonical timezone: a different zone is a different key.
	other, err := wallcron.Canonical("0 0 30 2 *", "UTC")
	if err != nil {
		t.Fatalf("Canonical UTC impossible: %v", err)
	}
	if other == canonical {
		t.Errorf("impossible schedules in different timezones share canonical %q", other)
	}
	// All-gap but satisfiable: predicate retained, distinct from never.
	allGap, err := wallcron.Canonical("* 2 1-7 10 */7", "Australia/Sydney")
	if err != nil {
		t.Fatalf("Canonical all-gap: %v", err)
	}
	if strings.Contains(allGap, "never") {
		t.Errorf("all-gap canonical = %q, want retained satisfiable predicate", allGap)
	}
	sydneyNever, err := wallcron.Canonical("0 0 31 4 *", "Australia/Sydney")
	if err != nil {
		t.Fatalf("Canonical Sydney never: %v", err)
	}
	if allGap == sydneyNever {
		t.Errorf("all-gap and calendar-impossible share canonical %q in Australia/Sydney", allGap)
	}
	// OR-rescued impossible day-of-month is satisfiable, not empty.
	rescued, err := wallcron.Canonical("0 0 31 4 MON", "UTC")
	if err != nil {
		t.Fatalf("Canonical OR-rescued: %v", err)
	}
	if strings.Contains(rescued, "never") {
		t.Errorf("OR-rescued canonical = %q, want retained predicate", rescued)
	}
}

// TestCanonicalTimezoneCatalogAuthority: the catalog bounds
// identifiers, not runtime rules. Unknown names are rejected even when
// a runtime database could load them; CanonicalTimezone never consults
// runtime zoneinfo.
func TestCanonicalTimezoneCatalogAuthority(t *testing.T) {
	for input, want := range map[string]string{
		"":                 "UTC",
		"  utc  ":          "UTC",
		"Etc/UTC":          "UTC",
		"us/eastern":       "America/New_York",
		"Africa/Accra":     "Africa/Abidjan",
		"AMERICA/NEW_YORK": "America/New_York",
	} {
		got, err := wallcron.CanonicalTimezone(input)
		if err != nil || got != want {
			t.Errorf("CanonicalTimezone(%q) = (%q, %v), want (%q, nil)", input, got, err, want)
		}
	}
	for _, input := range []string{
		"Mars/Olympus", "Local", "Factory", "posix/UTC", "right/UTC",
		"./UTC", "America/./New_York", "America/New_Yorkk",
		// Not in the catalog profile (merged away without backzone);
		// rejected whether or not a given runtime can load it.
		"Asia/Ulan_Ude",
	} {
		_, err := wallcron.CanonicalTimezone(input)
		if !errors.Is(err, wallcron.ErrInvalidTimezone) {
			t.Errorf("CanonicalTimezone(%q) error = %v, want ErrInvalidTimezone", input, err)
		}
		if _, err := wallcron.Parse("0 9 * * *", input); !errors.Is(err, wallcron.ErrInvalidTimezone) {
			t.Errorf("Parse timezone %q error = %v, want ErrInvalidTimezone", input, err)
		}
	}
	// If this runtime can load a non-catalog name, catalog authority
	// still rejects it. Factory is the loadable name the catalog
	// deliberately excludes on most systems.
	if _, err := time.LoadLocation("Factory"); err == nil {
		if _, err := wallcron.Parse("0 9 * * *", "Factory"); !errors.Is(err, wallcron.ErrInvalidTimezone) {
			t.Errorf("Parse loadable non-catalog Factory error = %v, want ErrInvalidTimezone", err)
		}
	}
	if got := wallcron.TimezoneCatalogVersion(); got != "2026f" {
		t.Errorf("TimezoneCatalogVersion() = %q, want 2026f", got)
	}
}

// TestTimezones: the catalog listing is canonical names only, sorted,
// and a fresh copy the caller may modify. Aliases stay accepted inputs
// but are not listed, because each resolves to a listed name.
func TestTimezones(t *testing.T) {
	zones := wallcron.Timezones()
	if len(zones) != 343 {
		t.Fatalf("Timezones() has %d names, want 343 (tzdata %s, catalog profile)",
			len(zones), wallcron.TimezoneCatalogVersion())
	}
	if zones[0] != "Africa/Abidjan" || zones[len(zones)-1] != "UTC" {
		t.Errorf("Timezones() runs %q to %q, want Africa/Abidjan to UTC",
			zones[0], zones[len(zones)-1])
	}
	for i := 1; i < len(zones); i++ {
		if zones[i-1] >= zones[i] {
			t.Errorf("Timezones()[%d:%d] = %q, %q, want strictly increasing (sorted, no duplicates)",
				i-1, i+1, zones[i-1], zones[i])
		}
	}
	for _, want := range []string{
		"Africa/Abidjan", "America/New_York", "Asia/Kolkata",
		"Australia/Sydney", "Etc/GMT-1", "Europe/Berlin", "UTC",
	} {
		if !slices.Contains(zones, want) {
			t.Errorf("Timezones() does not contain canonical name %q", want)
		}
	}
	for _, alias := range []string{
		"Africa/Accra", "Asia/Calcutta", "CET", "Etc/UTC", "Europe/Oslo",
		"Factory", "GMT", "Local", "US/Eastern",
	} {
		if slices.Contains(zones, alias) {
			t.Errorf("Timezones() contains %q, want canonical names only", alias)
		}
	}
	// Every listed name is canonical: it resolves to itself, in its
	// listed spelling, through the catalog.
	for _, zone := range zones {
		got, err := wallcron.CanonicalTimezone(zone)
		if err != nil || got != zone {
			t.Errorf("CanonicalTimezone(listed %q) = (%q, %v), want (%q, nil)", zone, got, err, zone)
		}
	}
	// Two results held at once are independent: modifying one must
	// not overwrite the other through shared backing storage.
	first, second := wallcron.Timezones(), wallcron.Timezones()
	first[0] = "Mars/Olympus"
	if second[0] != "Africa/Abidjan" {
		t.Errorf("second Timezones() result[0] = %q after modifying the first, want Africa/Abidjan (shared backing storage)", second[0])
	}
	// The result is a defensive copy: modifying it, including sorting
	// it in reverse and overwriting entries, affects neither the
	// catalog nor the next call.
	zones[0] = "Mars/Olympus"
	slices.Reverse(zones)
	if zones = append(zones, "Mars/Olympus"); len(zones) != 344 {
		t.Fatalf("append to Timezones() result = %d names, want 344", len(zones))
	}
	again := wallcron.Timezones()
	if len(again) != 343 || again[0] != "Africa/Abidjan" || again[len(again)-1] != "UTC" ||
		!slices.IsSorted(again) || slices.Contains(again, "Mars/Olympus") {
		t.Errorf("Timezones() after caller modified a previous result = %d names %q to %q, want the pristine catalog",
			len(again), again[0], again[len(again)-1])
	}
	if got, err := wallcron.CanonicalTimezone("Africa/Abidjan"); err != nil || got != "Africa/Abidjan" {
		t.Errorf("CanonicalTimezone after caller modified Timezones() result = (%q, %v), want (Africa/Abidjan, nil)", got, err)
	}
}

// TestValidateAtAnchored: occurrence validation is anchored at the
// caller's reference time, including historical anchors.
func TestValidateAtAnchored(t *testing.T) {
	schedule, err := wallcron.Parse("0 0 29 2 *", "UTC")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if validateErr := schedule.ValidateAt(time.Date(2096, 3, 1, 0, 0, 0, 0, time.UTC)); validateErr != nil {
		t.Errorf("ValidateAt across non-leap century: %v, want success (2104-02-29)", validateErr)
	}
	daily, err := wallcron.Parse("0 9 * * *", "America/New_York")
	if err != nil {
		t.Fatalf("Parse daily: %v", err)
	}
	if err := daily.ValidateAt(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Errorf("ValidateAt daily: %v, want success", err)
	}
}

// TestScheduleConcurrentUse: a Schedule is immutable after
// construction and safe for concurrent use; run under -race in CI.
func TestScheduleConcurrentUse(t *testing.T) {
	schedule, err := wallcron.Parse("*/5 1 * * *", "America/New_York")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	anchor := time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC)
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 50; j++ {
				_ = schedule.Next(anchor)
				_ = schedule.Canonical()
				_ = schedule.Equal(schedule) //nolint:gocritic // concurrent self-equality
				_ = schedule.String()
			}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}

// TestZeroInstantIsReserved pins the absence sentinel: it is never
// returned as an occurrence, and anchors before it still find the next
// supported occurrence instead of reporting no occurrence.
func TestZeroInstantIsReserved(t *testing.T) {
	anchor := time.Time{}.Add(-time.Second)
	for _, test := range []struct {
		expression string
		want       time.Time
	}{
		{"* * * * *", time.Time{}.Add(time.Minute)},
		{"0 0 * * *", time.Time{}.Add(24 * time.Hour)},
	} {
		schedule, err := wallcron.Parse(test.expression, "UTC")
		if err != nil {
			t.Fatalf("Parse(%q): %v", test.expression, err)
		}
		if got := schedule.Next(anchor); !got.Equal(test.want) {
			t.Errorf("Next(%q, before zero) = %v, want %v", test.expression, got, test.want)
		}
		if validateErr := schedule.ValidateAt(anchor); validateErr != nil {
			t.Errorf("ValidateAt(%q, before zero): %v, want nil", test.expression, validateErr)
		}
		got, err := wallcron.NextAfter(test.expression, "UTC", anchor)
		if err != nil || !got.Equal(test.want) {
			t.Errorf("NextAfter(%q, before zero) = %v, %v; want %v, nil", test.expression, got, err, test.want)
		}
	}
}

// TestPreZeroOccurrencesAreSupported pins that only the exact zero
// instant is reserved: earlier occurrences are returned normally.
func TestPreZeroOccurrencesAreSupported(t *testing.T) {
	schedule, err := wallcron.Parse("* * * * *", "UTC")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	anchor := time.Time{}.Add(-2 * time.Minute)
	want := time.Time{}.Add(-time.Minute)
	if got := schedule.Next(anchor); !got.Equal(want) {
		t.Errorf("Next(before zero) = %v, want pre-zero occurrence %v", got, want)
	}
}

func TestFullMonthAndWeekdayNamesRejected(t *testing.T) {
	for _, expression := range []string{"0 0 * JANUARY *", "0 0 * * MONDAY"} {
		if _, err := wallcron.Parse(expression, "UTC"); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", expression)
		}
	}
}
