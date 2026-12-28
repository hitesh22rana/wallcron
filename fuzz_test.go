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
// and a bounded Between agree step for step with a repeated-Next
// cursor, including exhaustion below the bound and NextN never
// returning more than requested, are strictly increasing and
// matching, and Between stays inside (anchor, end];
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
		// NextN and Between must agree step for step with an
		// independent repeated-Next cursor, including exhaustion:
		// stopping early, duplicating a yield or padding all break
		// the comparison, not just a wrong first value.
		nextN := schedule.NextN(anchor, 50)
		if len(nextN) > 50 {
			t.Fatalf("NextN(%q, %q) returned %d occurrences, want at most 50", expression, timezone, len(nextN))
		}
		cursor := anchor
		for i, occurrence := range nextN {
			want := schedule.Next(cursor)
			if want.IsZero() || !occurrence.Equal(want) || !occurrence.After(cursor) || !schedule.Matches(occurrence) {
				t.Fatalf("NextN(%q, %q)[%d] = %s, want repeated Next %s, matching", expression, timezone, i, occurrence, want)
			}
			cursor = occurrence
		}
		if len(nextN) < 50 && !schedule.Next(cursor).IsZero() {
			t.Fatalf("NextN(%q, %q) stopped at %v before the horizon did", expression, timezone, nextN)
		}
		end := anchor.Add(48 * time.Hour)
		count := 0
		cursor = anchor
		for occurrence := range schedule.Between(anchor, end) {
			want := schedule.Next(cursor)
			if want.IsZero() || want.After(end) || !occurrence.Equal(want) ||
				!occurrence.After(cursor) || !schedule.Matches(occurrence) {
				t.Fatalf("Between(%q, %q) yielded %s, want repeated Next %s inside (anchor, end], increasing, matching", expression, timezone, occurrence, want)
			}
			cursor = occurrence
			count++
			if count == 50 {
				break
			}
		}
		if count < 50 {
			if want := schedule.Next(cursor); !want.IsZero() && !want.After(end) {
				t.Fatalf("Between(%q, %q) stopped after %d yields, want %s next inside the window", expression, timezone, count, want)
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
