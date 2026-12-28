package wallcron_test

import (
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

func mustParse(t *testing.T, expression, timezone string) *wallcron.Schedule {
	t.Helper()
	schedule, err := wallcron.Parse(expression, timezone)
	if err != nil {
		t.Fatalf("Parse(%q, %q): %v", expression, timezone, err)
	}
	return schedule
}

func TestMatches(t *testing.T) {
	utc := func(year int, month time.Month, day, hour, minute, second int) time.Time {
		return time.Date(year, month, day, hour, minute, second, 0, time.UTC)
	}
	for _, tc := range []struct {
		expression string
		timezone   string
		instant    time.Time
		want       bool
	}{
		{"30 9 * * MON-FRI", "Asia/Kolkata", utc(2026, 12, 28, 4, 0, 0), true},
		{"30 9 * * MON-FRI", "Asia/Kolkata", utc(2026, 12, 27, 4, 0, 0), false},
		// Calendar fields use the local date, not UTC: 2026-12-31
		// Thursday UTC is already 2027-01-01 Friday in Kolkata.
		{"0 0 1 JAN *", "Asia/Kolkata", utc(2026, 12, 31, 18, 30, 0), true},
		{"0 0 * * FRI", "Asia/Kolkata", utc(2026, 12, 31, 18, 30, 0), true},
		{"30 9 * * *", "UTC", utc(2026, 12, 28, 9, 30, 1), false},
		{"30 9 * * *", "UTC", utc(2026, 12, 28, 9, 31, 0), false},
		{"30 9 * * *", "UTC", utc(2026, 12, 28, 10, 30, 0), false},
		{"0 0 1 1 *", "UTC", utc(2026, 2, 1, 0, 0, 0), false},
		{"0 0 */2 * MON", "UTC", utc(2026, 12, 28, 0, 0, 0), false},
		{"0 0 1-31/2 * MON", "UTC", utc(2026, 12, 28, 0, 0, 0), true},
		// Fold: fixed fields match only the first instant, star fields both.
		{"30 1 * * *", "America/New_York", utc(2026, 11, 1, 5, 30, 0), true},
		{"30 1 * * *", "America/New_York", utc(2026, 11, 1, 6, 30, 0), false},
		{"*/5 1 * * *", "America/New_York", utc(2026, 11, 1, 5, 30, 0), true},
		{"*/5 1 * * *", "America/New_York", utc(2026, 11, 1, 6, 30, 0), true},
		{"0 * * * *", "America/New_York", utc(2026, 11, 1, 6, 0, 0), true},
		{"0 0-23 * * *", "America/New_York", utc(2026, 11, 1, 6, 0, 0), false},
		// Gap wall times have no instant; the instants around the gap
		// map to other wall times and do not match.
		{"30 2 * * *", "America/New_York", utc(2026, 3, 8, 7, 30, 0), false},
		{"30 3 * * *", "America/New_York", utc(2026, 3, 8, 7, 30, 0), true},
		// Exact transition instants: spring-forward lands on 03:00,
		// fall-back second pass of 01:00 does not match fixed fields.
		{"0 3 * * *", "America/New_York", utc(2026, 3, 8, 7, 0, 0), true},
		{"0 1 * * *", "America/New_York", utc(2026, 11, 1, 6, 0, 0), false},
		{"30 0 * * *", "America/New_York", utc(2026, 11, 1, 4, 30, 0), true},
		{"30 2 * * *", "America/New_York", utc(2026, 11, 1, 7, 30, 0), true},
		{"0 0 * * *", "America/Goose_Bay", utc(1988, 10, 30, 2, 0, 0), true},
		// Midnight fold: the second pass of 00:00 on the later local
		// date does not match a fixed schedule.
		{"0 0 * * *", "America/Goose_Bay", utc(1988, 10, 30, 4, 0, 0), false},
		// Star-bit list order decides fold behavior.
		{"*/5,0 1 * * *", "America/New_York", utc(2026, 11, 1, 6, 30, 0), true},
		{"0,*/5 1 * * *", "America/New_York", utc(2026, 11, 1, 6, 30, 0), false},
		{"0,*/5 1 * * *", "America/New_York", utc(2026, 11, 1, 5, 30, 0), true},
		// Historical sub-minute offset: local alignment, not UTC.
		{"0 0 * * *", "Europe/Paris", time.Date(1890, 1, 1, 23, 50, 39, 0, time.UTC), true},
		{"0 0 * * *", "Europe/Paris", time.Date(1890, 1, 2, 0, 0, 0, 0, time.UTC), false},
		// Alignment guard is load-bearing on the star path, where no
		// first-candidate comparison masks it.
		{"* * * * *", "UTC", utc(2026, 12, 28, 9, 30, 1), false},
		{"* * * * *", "UTC", utc(2026, 12, 28, 9, 30, 0).Add(time.Nanosecond), false},
		{"* * * * *", "Europe/Paris", utc(1890, 1, 2, 0, 0, 0), false},
		{"* * * * *", "Europe/Paris", utc(1890, 1, 1, 23, 50, 39), true},
		// Reserved zero instant never matches, in any location;
		// pre-zero does.
		{"0 0 * * *", "UTC", time.Time{}, false},
		{"* * * * *", "UTC", time.Time{}.In(time.FixedZone("other", 3600)), false},
		{"* * * * *", "UTC", time.Time{}.Add(-time.Minute), true},
		{"0 0 * * *", "UTC", time.Time{}.Add(-24 * time.Hour), true},
	} {
		schedule := mustParse(t, tc.expression, tc.timezone)
		if got := schedule.Matches(tc.instant); got != tc.want {
			t.Errorf("Matches(%q, %q, %s) = %v, want %v",
				tc.expression, tc.timezone, tc.instant.Format(time.RFC3339), got, tc.want)
		}
	}
	// Nanosecond misalignment does not match.
	schedule := mustParse(t, "0 0 * * *", "UTC")
	if schedule.Matches(time.Date(2026, 1, 1, 0, 0, 0, 1, time.UTC)) {
		t.Errorf("Matches with nanosecond offset = true, want false")
	}
	// Consistency with Next: every Next result matches, for star and
	// fixed fold schedules alike.
	for _, expression := range []string{"*/5 1 * * *", "30 1 * * *"} {
		fold := mustParse(t, expression, "America/New_York")
		cursor := time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC)
		for range 30 {
			cursor = fold.Next(cursor)
			if !fold.Matches(cursor) {
				t.Fatalf("Next result %s for %q does not Match", cursor.Format(time.RFC3339), expression)
			}
		}
	}
}
