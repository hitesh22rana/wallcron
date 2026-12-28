package wallcron_test

import (
	"errors"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

// FuzzParse properties: Parse never panics on input; a parsed schedule
// round-trips through Expression/Timezone to an Equal schedule with an
// identical Canonical; Next is strictly after the anchor or zero;
// Prev is strictly before the anchor and matching, or zero; NextN
// and a bounded Between prefix agree with Next, are strictly
// increasing and matching, and stay inside (anchor, end];
// equivalence is reflexive and symmetric and agrees with
// canonical-string equality; and package-level Canonical (catalog
// only) succeeds exactly when the expression and timezone are valid,
// so a Parse failure alongside a Canonical success is only ever
// ErrTimezoneUnavailable. Canonical strings are not parseable and no
// property pretends otherwise.
func FuzzParse(f *testing.F) {
	seeds := []struct{ expression, timezone, otherExpression, otherTimezone string }{
		{"* * * * *", "UTC", "0-59 0-23 * * *", "Etc/UTC"},
		{"30 9 * * MON-FRI", "Asia/Kolkata", "30 9 * * 1-5", "asia/kolkata"},
		{"@daily", "", "0 0 * * *", "UTC"},
		{"*/5,0 1 * * *", "America/New_York", "0,*/5 1 * * *", "America/New_York"},
		{"0 0 30 2 *", "UTC", "* * 31 4 *", "UTC"},
		{"* 2 1-7 10 */7", "Australia/Sydney", "0 0 31 4 *", "Australia/Sydney"},
		{"0 0 29 2 */7", "Europe/Paris", "0 0 29 2 0", "Europe/Berlin"},
		{"not a cron expression", "Mars/Olympus", "@DAILY", "Local"},
		{"", "", "@every 1h", "Local"},
		{"0 0 * * 7", "us/eastern", "0 0 * * SUN", "America/New_York"},
	}
	for _, seed := range seeds {
		f.Add(seed.expression, seed.timezone, seed.otherExpression, seed.otherTimezone)
	}
	anchor := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, expression, timezone, otherExpression, otherTimezone string) {
		schedule, err := wallcron.Parse(expression, timezone)
		canonical, canonicalErr := wallcron.Canonical(expression, timezone)
		if err != nil {
			if schedule != nil {
				t.Fatalf("Parse(%q, %q) returned schedule and error %v", expression, timezone, err)
			}
			if canonicalErr == nil && !errors.Is(err, wallcron.ErrTimezoneUnavailable) {
				t.Fatalf("Parse(%q, %q) error = %v but Canonical succeeded with %q; want ErrTimezoneUnavailable",
					expression, timezone, err, canonical)
			}
			return
		}
		if canonicalErr != nil || canonical != schedule.Canonical() {
			t.Fatalf("Canonical(%q, %q) = (%q, %v), want %q", expression, timezone, canonical, canonicalErr, schedule.Canonical())
		}
		reparsed, err := wallcron.Parse(schedule.Expression(), schedule.Timezone())
		if err != nil {
			t.Fatalf("re-Parse(%q, %q): %v", schedule.Expression(), schedule.Timezone(), err)
		}
		if !schedule.Equal(reparsed) || schedule.Canonical() != reparsed.Canonical() {
			t.Fatalf("round trip changed identity: %q vs %q", schedule.Canonical(), reparsed.Canonical())
		}
		if !schedule.Equal(schedule) { //nolint:gocritic // reflexivity property
			t.Fatalf("Equal is not reflexive for %q", schedule.Canonical())
		}
		if next := schedule.Next(anchor); !next.IsZero() && !next.After(anchor) {
			t.Fatalf("Next(%q, %q) = %s, want strictly after %s or zero", expression, timezone, next, anchor)
		}
		if prev := schedule.Prev(anchor); !prev.IsZero() && (!prev.Before(anchor) || !schedule.Matches(prev)) {
			t.Fatalf("Prev(%q, %q) = %s, want a matching occurrence strictly before %s or zero", expression, timezone, prev, anchor)
		}
		nextN := schedule.NextN(anchor, 3)
		for i, occurrence := range nextN {
			if !occurrence.After(anchor) || !schedule.Matches(occurrence) ||
				(i > 0 && !occurrence.After(nextN[i-1])) {
				t.Fatalf("NextN(%q, %q) = %v, want matching occurrences strictly after %s, increasing", expression, timezone, nextN, anchor)
			}
		}
		if next := schedule.Next(anchor); (len(nextN) == 0) != next.IsZero() ||
			(len(nextN) > 0 && !nextN[0].Equal(next)) {
			t.Fatalf("NextN(%q, %q) = %v disagrees with Next = %s", expression, timezone, nextN, next)
		}
		end := anchor.Add(48 * time.Hour)
		count := 0
		for occurrence := range schedule.Between(anchor, end) {
			if !occurrence.After(anchor) || occurrence.After(end) || !schedule.Matches(occurrence) {
				t.Fatalf("Between(%q, %q) yielded %s outside (anchor, end] or not matching", expression, timezone, occurrence)
			}
			if count < len(nextN) && !occurrence.Equal(nextN[count]) {
				t.Fatalf("Between(%q, %q) prefix disagrees with NextN %v at %d", expression, timezone, nextN, count)
			}
			if len(nextN) < 3 && count >= len(nextN) {
				t.Fatalf("Between(%q, %q) yielded past the horizon stop in NextN %v", expression, timezone, nextN)
			}
			count++
			if count == 50 {
				break
			}
		}
		other, err := wallcron.Parse(otherExpression, otherTimezone)
		if err != nil {
			return
		}
		if schedule.Equal(other) != other.Equal(schedule) {
			t.Fatalf("Equal is not symmetric for %q and %q", schedule.Canonical(), other.Canonical())
		}
		if schedule.Equal(other) != (schedule.Canonical() == other.Canonical()) {
			t.Fatalf("Equal and canonical-string equality disagree for %q and %q",
				schedule.Canonical(), other.Canonical())
		}
	})
}
