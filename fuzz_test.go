package wallcron_test

import (
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

// FuzzParse properties: Parse never panics on input; a parsed schedule
// round-trips through Expression/Timezone to an Equal schedule with an
// identical Canonical; Next is strictly after the anchor or zero; and
// equivalence is reflexive. Canonical strings are not parseable and no
// property pretends otherwise.
func FuzzParse(f *testing.F) {
	seeds := []struct{ expression, timezone string }{
		{"* * * * *", "UTC"},
		{"30 9 * * MON-FRI", "Asia/Kolkata"},
		{"@daily", ""},
		{"*/5,0 1 * * *", "America/New_York"},
		{"0,*/5 1 * * *", "America/New_York"},
		{"0 0 30 2 *", "UTC"},
		{"* 2 1-7 10 */7", "Australia/Sydney"},
		{"0 0 29 2 */7", "Europe/Paris"},
		{"not a cron expression", "Mars/Olympus"},
		{"", ""},
		{"@every 1h", "Local"},
		{"0 0 * * 7", "us/eastern"},
	}
	for _, seed := range seeds {
		f.Add(seed.expression, seed.timezone)
	}
	anchor := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, expression, timezone string) {
		schedule, err := wallcron.Parse(expression, timezone)
		if err != nil {
			if schedule != nil {
				t.Fatalf("Parse(%q, %q) returned schedule and error %v", expression, timezone, err)
			}
			return
		}
		reparsed, err := wallcron.Parse(schedule.Expression(), schedule.Timezone())
		if err != nil {
			t.Fatalf("re-Parse(%q, %q): %v", schedule.Expression(), schedule.Timezone(), err)
		}
		if !schedule.Equal(reparsed) || schedule.Canonical() != reparsed.Canonical() {
			t.Fatalf("round trip changed identity: %q vs %q", schedule.Canonical(), reparsed.Canonical())
		}
		if !schedule.Equal(schedule) {
			t.Fatalf("Equal is not reflexive for %q", schedule.Canonical())
		}
		if next := schedule.Next(anchor); !next.IsZero() && !next.After(anchor) {
			t.Fatalf("Next(%q, %q) = %s, want strictly after %s or zero", expression, timezone, next, anchor)
		}
		canonical, err := wallcron.Canonical(expression, timezone)
		if err != nil || canonical != schedule.Canonical() {
			t.Fatalf("Canonical(%q, %q) = (%q, %v), want %q", expression, timezone, canonical, err, schedule.Canonical())
		}
	})
}
