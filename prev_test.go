package wallcron_test

import (
	"errors"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

func mustPrev(t *testing.T, expression, timezone string, before time.Time) time.Time {
	t.Helper()
	got, err := wallcron.PrevBefore(expression, timezone, before)
	if err != nil {
		t.Fatalf("PrevBefore(%q, %q, %s): %v", expression, timezone, before, err)
	}
	return got
}

func TestPrev(t *testing.T) {
	utc := time.UTC
	cases := []struct {
		expression, timezone string
		before, want         time.Time
	}{
		{"30 9 * * MON-FRI", "Asia/Kolkata", time.Date(2026, 1, 5, 0, 0, 0, 0, utc), time.Date(2026, 1, 2, 4, 0, 0, 0, utc)},
		{"0 0 * * *", "UTC", time.Date(2026, 1, 2, 0, 0, 0, 0, utc), time.Date(2026, 1, 1, 0, 0, 0, 0, utc)},
		{"* * * * *", "UTC", time.Date(2026, 1, 2, 0, 0, 30, 0, utc), time.Date(2026, 1, 2, 0, 0, 0, 0, utc)},
		// Fold: fixed once at first instant, star both.
		{"30 1 * * *", "America/New_York", time.Date(2026, 11, 1, 7, 0, 0, 0, utc), time.Date(2026, 11, 1, 5, 30, 0, 0, utc)},
		{"0 * * * *", "America/New_York", time.Date(2026, 11, 1, 7, 0, 0, 0, utc), time.Date(2026, 11, 1, 6, 0, 0, 0, utc)},
		{"*/5 1 * * *", "America/New_York", time.Date(2026, 11, 1, 6, 0, 0, 0, utc), time.Date(2026, 11, 1, 5, 55, 0, 0, utc)},
		// Gap day skipped backwards.
		{"30 2 * * *", "America/New_York", time.Date(2026, 3, 9, 0, 0, 0, 0, utc), time.Date(2026, 3, 7, 7, 30, 0, 0, utc)},
		// Midnight fold: previous occurrence on a later local date.
		{"* * * * *", "America/Goose_Bay", time.Date(1988, 10, 30, 2, 1, 0, 0, utc), time.Date(1988, 10, 30, 2, 0, 0, 0, utc)},
		{"* * * * *", "America/Goose_Bay", time.Date(2010, 11, 7, 3, 1, 0, 0, utc), time.Date(2010, 11, 7, 3, 0, 0, 0, utc)},
		// Fixed schedule too: midnight first fold on the later date.
		{"0 0 * * *", "America/Goose_Bay", time.Date(1988, 10, 30, 2, 1, 0, 0, utc), time.Date(1988, 10, 30, 2, 0, 0, 0, utc)},
		// Earlier date second fold beats later date first fold:
		// pins continuing past the first candidate found.
		{"* 0,23 * * *", "America/Goose_Bay", time.Date(1988, 10, 30, 3, 30, 0, 0, utc), time.Date(1988, 10, 30, 3, 29, 0, 0, utc)},
		// Month skips backwards with a weekday restriction.
		{"0 0 * 1 MON", "UTC", time.Date(2026, 6, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 26, 0, 0, 0, 0, utc)},
		// Historical seconds offset.
		{"0 0 * * *", "Europe/Paris", time.Date(1890, 1, 2, 0, 0, 0, 0, utc), time.Date(1890, 1, 1, 23, 50, 39, 0, utc)},
		// Apia skipped date.
		{"0 0 * * *", "Pacific/Apia", time.Date(2011, 12, 31, 0, 0, 0, 0, utc), time.Date(2011, 12, 30, 10, 0, 0, 0, utc)},
		// Leap day across non-leap century, backwards.
		{"0 0 29 2 */7", "UTC", time.Date(2128, 2, 29, 0, 0, 0, 0, utc), time.Date(2088, 2, 29, 0, 0, 0, 0, utc)},
		// Month skipping backwards across year boundary.
		{"0 0 1 1 *", "UTC", time.Date(2026, 6, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 1, 0, 0, 0, 0, utc)},
		{"0 0 31 12 *", "UTC", time.Date(2026, 1, 15, 0, 0, 0, 0, utc), time.Date(2025, 12, 31, 0, 0, 0, 0, utc)},
		// Local calendar fields, not UTC: 2026-12-31 Thu UTC is
		// 2027-01-01 Fri in Kolkata; anchor just after local midnight.
		{"0 0 1 JAN *", "Asia/Kolkata", time.Date(2026, 12, 31, 18, 31, 0, 0, utc), time.Date(2026, 12, 31, 18, 30, 0, 0, utc)},
		{"0 0 * * FRI", "Asia/Kolkata", time.Date(2026, 12, 31, 18, 31, 0, 0, utc), time.Date(2026, 12, 31, 18, 30, 0, 0, utc)},
		// Exact transition instants.
		{"0 3 * * *", "America/New_York", time.Date(2026, 3, 8, 7, 0, 1, 0, utc), time.Date(2026, 3, 8, 7, 0, 0, 0, utc)},
		{"0 1 * * *", "America/New_York", time.Date(2026, 11, 1, 6, 0, 1, 0, utc), time.Date(2026, 11, 1, 5, 0, 0, 0, utc)},
		{"0 * * * *", "America/New_York", time.Date(2026, 11, 1, 6, 0, 1, 0, utc), time.Date(2026, 11, 1, 6, 0, 0, 0, utc)},
		// Anchor misalignment: seconds and nanoseconds.
		{"* * * * *", "UTC", time.Date(2026, 12, 28, 9, 30, 1, 0, utc), time.Date(2026, 12, 28, 9, 30, 0, 0, utc)},
		{"* * * * *", "UTC", time.Date(2026, 12, 28, 9, 30, 0, 1, utc), time.Date(2026, 12, 28, 9, 30, 0, 0, utc)},
	}
	for _, tc := range cases {
		if got := mustPrev(t, tc.expression, tc.timezone, tc.before); !got.Equal(tc.want) {
			t.Errorf("PrevBefore(%q, %q, %s) = %s, want %s", tc.expression, tc.timezone, tc.before, got, tc.want)
		}
	}
}

// TestPrevPublicHorizonIsFullCycle pins that public Prev passes the
// full 146097-day horizon, not a shorter window: the Sydney all-gap
// schedule last occurred in 2007 (before the October spring-forward
// moved to the first Sunday), so from the same local date one
// Gregorian cycle later that occurrence sits exactly on the horizon
// endpoint, and one day later it is outside. A horizon of 106751 days
// (a saturated time.Duration) or even horizonDays-1 misses it. The
// expectation rests on runtime timezone rules, like the all-gap
// fixture: a rule change restoring October occurrences would move
// the last occurrence and this test with it.
func TestPrevPublicHorizonIsFullCycle(t *testing.T) {
	want := time.Date(2007, 10, 6, 16, 59, 0, 0, time.UTC)
	if got := mustPrev(t, "* 2 1-7 10 */7", "Australia/Sydney", time.Date(2400, 1, 1, 0, 0, 0, 0, time.UTC)); !got.Equal(want) {
		t.Errorf("PrevBefore 392 years back = %s, want %s", got, want)
	}
	if got := mustPrev(t, "* 2 1-7 10 */7", "Australia/Sydney", time.Date(2407, 10, 7, 0, 0, 0, 0, time.UTC)); !got.Equal(want) {
		t.Errorf("PrevBefore at horizon endpoint = %s, want %s", got, want)
	}
	if _, err := wallcron.PrevBefore("* 2 1-7 10 */7", "Australia/Sydney", time.Date(2407, 10, 8, 0, 0, 0, 0, time.UTC)); !errors.Is(err, wallcron.ErrNoOccurrence) {
		t.Errorf("PrevBefore past horizon endpoint error = %v, want ErrNoOccurrence", err)
	}
}

func TestPrevZeroInstant(t *testing.T) {
	schedule, err := wallcron.Parse("* * * * *", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	// Anchor just after zero: zero itself is skipped, previous is pre-zero.
	got := schedule.Prev(time.Date(1, 1, 1, 0, 1, 0, 0, time.UTC))
	want := time.Date(0, 12, 31, 23, 59, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("Prev after zero = %s, want %s", got, want)
	}
	got = schedule.Prev(time.Time{})
	if !got.Equal(want) {
		t.Errorf("Prev(zero) = %s, want %s", got, want)
	}
	// Zero instant in another location is still the reserved instant.
	got = schedule.Prev(time.Time{}.In(time.FixedZone("other", 3600)))
	if !got.Equal(want) {
		t.Errorf("Prev(zero in other location) = %s, want %s", got, want)
	}
	// In UTC+1, zero is 01:00 local. The search must continue to 00:59
	// on the same wall date instead of skipping to the previous date.
	east := mustParse(t, "* * * * *", "Etc/GMT-1")
	got = east.Prev(time.Time{}.Add(time.Second))
	if !got.Equal(want) {
		t.Errorf("Prev just after zero in UTC+1 = %s, want %s", got, want)
	}
}

func TestPrevNoOccurrence(t *testing.T) {
	if _, err := wallcron.PrevBefore("0 0 30 2 *", "UTC", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); !errors.Is(err, wallcron.ErrNoOccurrence) {
		t.Errorf("PrevBefore impossible error = %v, want ErrNoOccurrence", err)
	}
	_, msgErr := wallcron.PrevBefore("0 0 30 2 *", "UTC", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	wantMessage := "wallcron: no occurrence: cron expression \"0 0 30 2 *\" has no occurrence within the search horizon before 2026-01-01T00:00:00Z in timezone UTC; " +
		"check the scheduled time as well as the day-of-month and month fields"
	if msgErr == nil || msgErr.Error() != wantMessage {
		t.Errorf("PrevBefore impossible message = %v, want %q", msgErr, wantMessage)
	}
	if _, err := wallcron.PrevBefore("bad", "UTC", time.Now()); !errors.Is(err, wallcron.ErrInvalidExpression) {
		t.Errorf("PrevBefore invalid error = %v, want ErrInvalidExpression", err)
	}
	schedule, err := wallcron.Parse("0 0 30 2 *", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if got := schedule.Prev(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); !got.IsZero() {
		t.Errorf("impossible Prev = %s, want zero", got)
	}
}

// TestPrevOracleSweep mirrors the Next sweep in reverse.
func TestPrevOracleSweep(t *testing.T) {
	utc := time.UTC
	cases := []struct {
		timezone, expression string
		start                time.Time
	}{
		{"America/New_York", "30 1 * * *", time.Date(2026, 10, 30, 0, 0, 0, 0, utc)},
		{"America/New_York", "* * * * *", time.Date(2026, 10, 31, 0, 0, 0, 0, utc)},
		{"America/New_York", "0 * * * *", time.Date(2026, 10, 31, 0, 0, 0, 0, utc)},
		{"America/Goose_Bay", "* * * * *", time.Date(2010, 11, 6, 0, 0, 0, 0, utc)},
		{"Australia/Lord_Howe", "* * * * *", time.Date(2026, 4, 3, 0, 0, 0, 0, utc)},
		{"Pacific/Apia", "0 0 * * *", time.Date(2011, 12, 28, 0, 0, 0, 0, utc)},
		{"Asia/Beirut", "30 23 * * *", time.Date(2026, 10, 23, 0, 0, 0, 0, utc)},
		{"Antarctica/Troll", "0 2 * * *", time.Date(2026, 10, 23, 0, 0, 0, 0, utc)},
		// Day-restricted midnight fold (dom/dow OR), seconds-offset
		// historical zone, and fold zones the Next sweep covers.
		{"America/Goose_Bay", "0 0 29-31 10 0", time.Date(1988, 10, 29, 9, 0, 0, 0, utc)},
		{"Europe/Paris", "0 0 * * *", time.Date(1890, 1, 1, 0, 0, 0, 0, utc)},
		{"Asia/Beirut", "30 23 * * *", time.Date(2021, 10, 29, 0, 0, 0, 0, utc)},
		{"America/Havana", "30 0 * * *", time.Date(2026, 10, 31, 0, 0, 0, 0, utc)},
		{"Africa/Casablanca", "30 2 * * *", time.Date(2026, 3, 20, 0, 0, 0, 0, utc)},
		{"Pacific/Chatham", "45 3 * * *", time.Date(2026, 4, 3, 0, 0, 0, 0, utc)},
		{"Antarctica/Troll", "30 2 * * *", time.Date(2026, 10, 23, 0, 0, 0, 0, utc)},
	}
	for _, tc := range cases {
		for step := 0; step < 17; step++ {
			before := tc.start.Add(time.Duration(step) * 6 * time.Hour)
			got := mustPrev(t, tc.expression, tc.timezone, before)
			want := oraclePrev(t, tc.expression, tc.timezone, before)
			if !got.Equal(want) {
				t.Errorf("PrevBefore(%q, %q, %s) = %s, oracle %s", tc.expression, tc.timezone, before, got, want)
			}
		}
	}
}

// TestPrevNextRoundTrip: Prev(Next(t)) and Next(Prev(t)) bracket t.
func TestPrevNextRoundTrip(t *testing.T) {
	schedule, err := wallcron.Parse("*/17 3-20 * * *", "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		anchor := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * 37 * time.Minute)
		next := schedule.Next(anchor)
		if got := schedule.Prev(next); got.After(anchor) {
			t.Fatalf("Prev(Next(%s)) = %s, want <= anchor", anchor, got)
		}
		prev := schedule.Prev(anchor)
		if got := schedule.Next(prev); got.Before(anchor) {
			t.Fatalf("Next(Prev(%s)) = %s, want at or after anchor", anchor, got)
		} else if schedule.Matches(anchor) && !got.Equal(anchor) {
			t.Fatalf("Next(Prev(%s)) = %s, want anchor itself", anchor, got)
		}
		if got := schedule.Prev(schedule.Next(prev)); !got.Equal(prev) {
			t.Fatalf("Prev(Next(%s)) = %s, want %s", prev, got, prev)
		}
		if !schedule.Matches(prev) || !schedule.Matches(next) {
			t.Fatalf("prev/next not occurrences: %s %s", prev, next)
		}
	}
}
