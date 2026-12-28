package wallcron_test

import (
	"errors"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

func mustNext(t *testing.T, expression, timezone string, after time.Time) time.Time {
	t.Helper()
	next, err := wallcron.NextAfter(expression, timezone, after)
	if err != nil {
		t.Fatalf("NextAfter(%q, %q): %v", expression, timezone, err)
	}
	return next
}

func TestNext(t *testing.T) {
	utc := time.UTC
	tests := []struct {
		name       string
		expression string
		timezone   string
		after      time.Time
		want       time.Time
	}{
		{
			name:       "every minute strictly after boundary",
			expression: "* * * * *",
			after:      time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			want:       time.Date(2026, 1, 1, 0, 1, 0, 0, utc),
		},
		{
			name:       "step minutes",
			expression: "*/15 * * * *",
			after:      time.Date(2026, 1, 1, 0, 7, 30, 0, utc),
			want:       time.Date(2026, 1, 1, 0, 15, 0, 0, utc),
		},
		{
			name:       "single value with step runs from that value",
			expression: "2/15 * * * *",
			after:      time.Date(2026, 1, 1, 0, 2, 0, 0, utc),
			want:       time.Date(2026, 1, 1, 0, 17, 0, 0, utc),
		},
		{
			name:       "range with step and weekday names",
			expression: "0 9-17/2 * * MON-FRI",
			after:      time.Date(2026, 1, 2, 17, 0, 0, 0, utc), // Friday
			want:       time.Date(2026, 1, 5, 9, 0, 0, 0, utc),  // Monday
		},
		{
			name:       "list and month name",
			expression: "30 8 1,15 JAN *",
			after:      time.Date(2026, 1, 1, 8, 30, 0, 0, utc),
			want:       time.Date(2026, 1, 15, 8, 30, 0, 0, utc),
		},
		{
			name:       "day-of-month and day-of-week OR semantics",
			expression: "0 0 13 * FRI",
			after:      time.Date(2026, 1, 1, 0, 0, 0, 0, utc), // Thursday
			want:       time.Date(2026, 1, 2, 0, 0, 0, 0, utc), // Friday, not the 13th
		},
		{
			name:       "restricted day-of-month with star day-of-week",
			expression: "0 0 13 * *",
			after:      time.Date(2026, 1, 13, 0, 0, 0, 0, utc),
			want:       time.Date(2026, 2, 13, 0, 0, 0, 0, utc),
		},
		{
			name:       "leap day",
			expression: "0 0 29 2 *",
			after:      time.Date(2027, 3, 1, 0, 0, 0, 0, utc),
			want:       time.Date(2028, 2, 29, 0, 0, 0, 0, utc),
		},
		{
			name:       "timezone offset",
			expression: "0 9 * * *",
			timezone:   "Asia/Kolkata",
			after:      time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			want:       time.Date(2026, 1, 1, 3, 30, 0, 0, utc),
		},
		{
			name:       "daily descriptor in timezone",
			expression: "@daily",
			timezone:   "America/New_York",
			after:      time.Date(2026, 1, 1, 12, 0, 0, 0, utc),
			want:       time.Date(2026, 1, 2, 5, 0, 0, 0, utc),
		},
		{
			name:       "spring forward gap time skipped",
			expression: "30 2 * * *",
			timezone:   "America/New_York",
			after:      time.Date(2026, 3, 8, 0, 0, 0, 0, utc), // DST starts 2026-03-08 02:00 local
			want:       time.Date(2026, 3, 9, 6, 30, 0, 0, utc),
		},
		{
			name:       "fall back ambiguous time first occurrence",
			expression: "30 1 * * *",
			timezone:   "America/New_York",
			after:      time.Date(2026, 11, 1, 0, 0, 0, 0, utc), // DST ends 2026-11-01 02:00 local
			want:       time.Date(2026, 11, 1, 5, 30, 0, 0, utc),
		},
		{
			name:       "fall back does not repeat ambiguous time",
			expression: "30 1 * * *",
			timezone:   "America/New_York",
			after:      time.Date(2026, 11, 1, 5, 30, 0, 0, utc),
			want:       time.Date(2026, 11, 2, 6, 30, 0, 0, utc),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mustNext(t, tc.expression, tc.timezone, tc.after)
			if !got.Equal(tc.want) {
				t.Fatalf("next = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestNextSteppedDayStarSemantics pins the Vixie star rule: a day field
// starting with "*" carries the star bit even when stepped, so the day
// fields AND together and the stepped set still restricts. Expected
// dates are hand-computed from the 2026 calendar (2026-01-01 is a
// Thursday, so January Mondays are the 5th, 12th, 19th and 26th).
func TestNextSteppedDayStarSemantics(t *testing.T) {
	utc := time.UTC
	tests := []struct {
		name       string
		expression string
		after      time.Time
		want       time.Time
	}{
		{
			// Odd-date Mondays only: January 5 and 19, then February 9
			// (February 2 is a Monday but an even date). OR semantics
			// would give January 3 (odd Saturday) instead.
			name:       "stepped day-of-month star ANDs with weekday",
			expression: "0 0 */2 * MON",
			after:      time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			want:       time.Date(2026, 1, 5, 0, 0, 0, 0, utc),
		},
		{
			name:       "stepped day-of-month star skips even Monday",
			expression: "0 0 */2 * MON",
			after:      time.Date(2026, 1, 5, 0, 0, 0, 0, utc),
			want:       time.Date(2026, 1, 19, 0, 0, 0, 0, utc),
		},
		{
			name:       "stepped day-of-month star across month boundary",
			expression: "0 0 */2 * MON",
			after:      time.Date(2026, 1, 19, 0, 0, 0, 0, utc),
			want:       time.Date(2026, 2, 9, 0, 0, 0, 0, utc),
		},
		{
			// The restricted spelling of the same value sets ORs: odd
			// dates or Mondays, so January 3 (odd Saturday) qualifies.
			name:       "restricted odd dates OR with weekday",
			expression: "0 0 1-31/2 * MON",
			after:      time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			want:       time.Date(2026, 1, 3, 0, 0, 0, 0, utc),
		},
		{
			// A star item that does not start the field carries no star
			// bit, so this restricted odd-date set also ORs.
			name:       "star item later in list is restricted",
			expression: "0 0 15,*/2 * MON",
			after:      time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			want:       time.Date(2026, 1, 3, 0, 0, 0, 0, utc),
		},
		{
			// "*/2" in day-of-week is Sunday/Tuesday/Thursday/Saturday;
			// the 13th falls on one of those in January (Tuesday) and
			// next in June (Saturday): February, March, April and May
			// 13ths are Friday, Friday, Monday and Wednesday.
			name:       "stepped day-of-week star ANDs with day-of-month",
			expression: "0 0 13 * */2",
			after:      time.Date(2026, 1, 13, 0, 0, 0, 0, utc),
			want:       time.Date(2026, 6, 13, 0, 0, 0, 0, utc),
		},
		{
			// Both fields stepped stars: odd dates that are also
			// Sunday/Tuesday/Thursday/Saturday. After Saturday
			// January 3 the next is Sunday January 11 (January 5 is an
			// odd Monday, January 7 an odd Wednesday, January 9 an odd
			// Friday, and the even dates in between do not qualify).
			name:       "both day fields stepped stars",
			expression: "0 0 */2 * */2",
			after:      time.Date(2026, 1, 3, 0, 0, 0, 0, utc),
			want:       time.Date(2026, 1, 11, 0, 0, 0, 0, utc),
		},
		{
			// "*/7" in day-of-week is Sundays only, so this is February
			// 29 on a Sunday: 2032, then every 28 years, with a
			// forty-year gap across the non-leap century year 2100.
			name:       "leap day pinned to Sunday across non-leap century",
			expression: "0 0 29 2 */7",
			after:      time.Date(2088, 2, 29, 0, 0, 0, 0, utc),
			want:       time.Date(2128, 2, 29, 0, 0, 0, 0, utc),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mustNext(t, tc.expression, "UTC", tc.after)
			if !got.Equal(tc.want) {
				t.Fatalf("next = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestNextDayOfWeekSeven pins day-of-week 7 as Sunday: ranges treat it
// positionally as the day after Saturday, expansion canonicalizes it
// to 0, and stepped forms keep the meanings they had before 7 was
// accepted. 2026-01-01 is a Thursday, so January 2-5 2026 are Friday
// through Monday.
func TestNextDayOfWeekSeven(t *testing.T) {
	utc := time.UTC
	tests := []struct {
		name       string
		expression string
		after      time.Time
		want       time.Time
	}{
		{"7 is Sunday", "0 0 * * 7", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 4, 0, 0, 0, 0, utc)},
		{"7-7 is Sunday", "0 0 * * 7-7", time.Date(2026, 1, 4, 0, 0, 0, 0, utc), time.Date(2026, 1, 11, 0, 0, 0, 0, utc)},
		{"5-7 is Friday through Sunday", "0 0 * * 5-7", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 2, 0, 0, 0, 0, utc)},
		{"5-7 reaches Sunday", "0 0 * * 5-7", time.Date(2026, 1, 3, 0, 0, 0, 0, utc), time.Date(2026, 1, 4, 0, 0, 0, 0, utc)},
		{"5-7 wraps to Friday", "0 0 * * 5-7", time.Date(2026, 1, 4, 0, 0, 0, 0, utc), time.Date(2026, 1, 9, 0, 0, 0, 0, utc)},
		{"0-7 is every day", "0 0 * * 0-7", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 2, 0, 0, 0, 0, utc)},
		{"SUN-7 is every day", "0 0 * * SUN-7", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 2, 0, 0, 0, 0, utc)},
		{"SAT-7 is the weekend", "0 0 * * SAT-7", time.Date(2026, 1, 2, 0, 0, 0, 0, utc), time.Date(2026, 1, 3, 0, 0, 0, 0, utc)},
		{"SAT-7 reaches Sunday", "0 0 * * SAT-7", time.Date(2026, 1, 3, 0, 0, 0, 0, utc), time.Date(2026, 1, 4, 0, 0, 0, 0, utc)},
		{"list with 7", "0 0 * * 7,1", time.Date(2026, 1, 2, 0, 0, 0, 0, utc), time.Date(2026, 1, 4, 0, 0, 0, 0, utc)},
		{"list with 7 and 0 deduplicates Sunday", "0 0 * * 0,7", time.Date(2026, 1, 4, 0, 0, 0, 0, utc), time.Date(2026, 1, 11, 0, 0, 0, 0, utc)},
		// Stepped ranges step positionally through 7.
		{"5-7/2 is Friday and Sunday", "0 0 * * 5-7/2", time.Date(2026, 1, 2, 0, 0, 0, 0, utc), time.Date(2026, 1, 4, 0, 0, 0, 0, utc)},
		{"0-7/2 is Sunday Tuesday Thursday Saturday", "0 0 * * 0-7/2", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 3, 0, 0, 0, 0, utc)},
		{"1-7/2 adds Sunday", "0 0 * * 1-7/2", time.Date(2026, 1, 2, 0, 0, 0, 0, utc), time.Date(2026, 1, 4, 0, 0, 0, 0, utc)},
		{"0-7/7 is Sunday alone", "0 0 * * 0-7/7", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 4, 0, 0, 0, 0, utc)},
		// A single value with a step starts at its canonical value,
		// so 7/2 means the same as SUN/2 and 0/2, and forms that
		// predate 7 keep their meaning: 1/2 has no Sunday and 5/2
		// is Friday alone.
		{"7/2 is Sunday Tuesday Thursday Saturday", "0 0 * * 7/2", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 3, 0, 0, 0, 0, utc)},
		{"7/1 is every day", "0 0 * * 7/1", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 2, 0, 0, 0, 0, utc)},
		{"1/2 unchanged without Sunday", "0 0 * * 1/2", time.Date(2026, 1, 2, 0, 0, 0, 0, utc), time.Date(2026, 1, 5, 0, 0, 0, 0, utc)},
		{"5/2 unchanged Friday alone", "0 0 * * 5/2", time.Date(2026, 1, 2, 0, 0, 0, 0, utc), time.Date(2026, 1, 9, 0, 0, 0, 0, utc)},
		{"star step unchanged", "0 0 * * */2", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 3, 0, 0, 0, 0, utc)},
		{"star step 7 is Sunday", "0 0 * * */7", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), time.Date(2026, 1, 4, 0, 0, 0, 0, utc)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mustNext(t, tc.expression, "UTC", tc.after)
			if !got.Equal(tc.want) {
				t.Fatalf("next = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestDescriptorEquivalence(t *testing.T) {
	after := time.Date(2026, 6, 15, 12, 34, 56, 0, time.UTC)
	descriptors := map[string]string{
		"@yearly":   "0 0 1 1 *",
		"@annually": "0 0 1 1 *",
		"@monthly":  "0 0 1 * *",
		"@weekly":   "0 0 * * 0",
		"@daily":    "0 0 * * *",
		"@midnight": "0 0 * * *",
		"@hourly":   "0 * * * *",
	}
	for descriptor, equivalent := range descriptors {
		if got, want := mustNext(t, descriptor, "UTC", after), mustNext(t, equivalent, "UTC", after); !got.Equal(want) {
			t.Errorf("%s next = %s, want %s (same as %q)", descriptor, got, want, equivalent)
		}
	}
}

func TestParseNormalization(t *testing.T) {
	schedule, err := wallcron.Parse("  */15   9-17  * *  MON-FRI ", "")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got, want := schedule.Expression(), "*/15 9-17 * * MON-FRI"; got != want {
		t.Errorf("expression = %q, want %q", got, want)
	}
	if got, want := schedule.Timezone(), "UTC"; got != want {
		t.Errorf("timezone = %q, want %q", got, want)
	}
}

func TestParseRejects(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		timezone   string
	}{
		{"empty expression", "", "UTC"},
		{"blank expression", "   ", "UTC"},
		{"seconds field", "0 */15 * * * *", "UTC"},
		{"four fields", "*/15 * * *", "UTC"},
		{"every descriptor", "@every 1h", "UTC"},
		{"tz prefix", "TZ=UTC 0 9 * * *", "UTC"},
		{"cron tz prefix", "CRON_TZ=UTC 0 9 * * *", "UTC"},
		{"unknown descriptor", "@reboot", "UTC"},
		{"constructor descriptor", "@constructor", "UTC"},
		{"toString descriptor", "@toString", "UTC"},
		{"proto descriptor", "@__proto__", "UTC"},
		{"hasOwnProperty descriptor", "@hasOwnProperty", "UTC"},
		{"constructor month name", "0 0 * constructor *", "UTC"},
		{"toString weekday name", "0 0 * * toString", "UTC"},
		{"minute out of range", "60 * * * *", "UTC"},
		{"hour out of range", "0 24 * * *", "UTC"},
		{"day out of range", "0 0 32 * *", "UTC"},
		{"month out of range", "0 0 1 13 *", "UTC"},
		{"weekday out of range", "0 0 * * 8", "UTC"},
		{"weekday range beyond 7", "0 0 * * 7-8", "UTC"},
		{"weekday range from 7 backwards", "0 0 * * 7-SUN", "UTC"},
		{"weekday range from 7 to Saturday", "0 0 * * 7-SAT", "UTC"},
		{"zero step", "*/0 * * * *", "UTC"},
		{"garbage", "not a cron expression", "UTC"},
		{"invalid timezone", "0 9 * * *", "Mars/Olympus"},
		{"local timezone", "0 9 * * *", "Local"},
		{"local timezone lowercase", "0 9 * * *", "local"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := wallcron.Parse(tc.expression, tc.timezone); err == nil {
				t.Fatalf("Parse(%q, %q) succeeded, want error", tc.expression, tc.timezone)
			}
		})
	}
}

// TestNextFallBackFoldSplit pins the fall-back split: a schedule whose
// minute or hour field carries the star bit fires at both instants of
// an ambiguous wall time, keeping its cadence through the fold, while a
// fixed-time schedule (neither field starts with "*") fires once, at
// the first instant, wherever the anchor sits. 2026-11-01
// America/New_York falls back at 02:00 EDT to 01:00 EST, so 01:30 local
// occurs at 05:30Z (EDT) and again at 06:30Z (EST).
func TestNextFallBackFoldSplit(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		after      time.Time
		want       time.Time
	}{
		{
			name:       "fixed time anchor inside second fold skips to next day",
			expression: "30 1 * * *",
			after:      time.Date(2026, 11, 1, 6, 15, 0, 0, time.UTC), // 01:15 EST, second pass
			want:       time.Date(2026, 11, 2, 6, 30, 0, 0, time.UTC),
		},
		{
			name:       "fixed time anchor at second fold start skips to next day",
			expression: "30 1 * * *",
			after:      time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC), // 01:00 EST, second pass
			want:       time.Date(2026, 11, 2, 6, 30, 0, 0, time.UTC),
		},
		{
			name:       "fixed time fires at first instant only",
			expression: "30 1 * * *",
			after:      time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC), // 01:30 EDT, first pass
			want:       time.Date(2026, 11, 2, 6, 30, 0, 0, time.UTC),
		},
		{
			// A list that does not start with a star item carries
			// no star bit, so this is a fixed-time schedule even
			// though its minute set came from a stepped item.
			name:       "star item later in minute list is fixed",
			expression: "45,*/30 1 * * *",
			after:      time.Date(2026, 11, 1, 5, 45, 0, 0, time.UTC), // 01:45 EDT, first pass
			want:       time.Date(2026, 11, 2, 6, 0, 0, 0, time.UTC),
		},
		{
			name:       "every minute anchored in repeated hour continues in second pass",
			expression: "* * * * *",
			after:      time.Date(2026, 11, 1, 6, 15, 0, 0, time.UTC), // 01:15 EST, second pass
			want:       time.Date(2026, 11, 1, 6, 16, 0, 0, time.UTC),
		},
		{
			name:       "every minute at end of first pass enters second pass",
			expression: "* * * * *",
			after:      time.Date(2026, 11, 1, 5, 59, 0, 0, time.UTC), // 01:59 EDT, first pass
			want:       time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC),  // 01:00 EST, second pass
		},
		{
			name:       "every minute before repeated hour enters first pass",
			expression: "* * * * *",
			after:      time.Date(2026, 11, 1, 4, 59, 0, 0, time.UTC), // 00:59 EDT
			want:       time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC),
		},
		{
			// Wall order is not instant order across the fold:
			// 01:01 first-fold (05:01Z) precedes 01:00 second-fold
			// (06:00Z), so the earliest candidate past the anchor
			// wins, not the first in wall order.
			name:       "every minute inside first pass stays in first pass",
			expression: "* * * * *",
			after:      time.Date(2026, 11, 1, 5, 0, 30, 0, time.UTC), // 01:00:30 EDT, first pass
			want:       time.Date(2026, 11, 1, 5, 1, 0, 0, time.UTC),
		},
		{
			name:       "stepped minute star fires in second pass",
			expression: "*/5 * * * *",
			after:      time.Date(2026, 11, 1, 5, 55, 0, 0, time.UTC), // 01:55 EDT, first pass
			want:       time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC),  // 01:00 EST, second pass
		},
		{
			name:       "stepped minute star in fixed hour fires in second pass",
			expression: "*/5 1 * * *",
			after:      time.Date(2026, 11, 1, 6, 55, 0, 0, time.UTC), // 01:55 EST, second pass
			want:       time.Date(2026, 11, 2, 6, 0, 0, 0, time.UTC),
		},
		{
			name:       "star hour fires at both folds",
			expression: "0 * * * *",
			after:      time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC), // 01:00 EDT, first pass
			want:       time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC), // 01:00 EST, second pass
		},
		{
			name:       "star list minute fires in second pass",
			expression: "*/30,45 1 * * *",
			after:      time.Date(2026, 11, 1, 5, 45, 0, 0, time.UTC), // 01:45 EDT, first pass
			want:       time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC),  // 01:00 EST, second pass
		},
		{
			// The gap side is unchanged: a star schedule does not
			// fire inside the spring-forward gap. 2026-03-08
			// springs forward 02:00 EST to 03:00 EDT.
			name:       "every minute across spring forward gap",
			expression: "* * * * *",
			after:      time.Date(2026, 3, 8, 6, 59, 0, 0, time.UTC), // 01:59 EST
			want:       time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC),  // 03:00 EDT
		},
		{
			name:       "stepped minute star in gap hour waits a day",
			expression: "*/5 2 * * *",
			after:      time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC),
			want:       time.Date(2026, 3, 9, 6, 0, 0, 0, time.UTC), // Mar 9 02:00 EDT
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mustNext(t, tc.expression, "America/New_York", tc.after)
			if !got.Equal(tc.want) {
				t.Fatalf("next = %s, want %s", got, tc.want)
			}
		})
	}

	// Sequences through the fold: both passes fire, in instant order,
	// with no gap or repeat in the cadence.
	sequences := []struct {
		name       string
		expression string
		after      time.Time
		want       []time.Time
	}{
		{
			name:       "every minute sequence",
			expression: "* * * * *",
			after:      time.Date(2026, 11, 1, 5, 58, 0, 0, time.UTC),
			want: []time.Time{
				time.Date(2026, 11, 1, 5, 59, 0, 0, time.UTC), // 01:59 EDT
				time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC),  // 01:00 EST
				time.Date(2026, 11, 1, 6, 1, 0, 0, time.UTC),
				time.Date(2026, 11, 1, 6, 2, 0, 0, time.UTC),
			},
		},
		{
			name:       "stepped minute sequence",
			expression: "*/5 * * * *",
			after:      time.Date(2026, 11, 1, 5, 50, 0, 0, time.UTC),
			want: []time.Time{
				time.Date(2026, 11, 1, 5, 55, 0, 0, time.UTC), // 01:55 EDT
				time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC),  // 01:00 EST
				time.Date(2026, 11, 1, 6, 5, 0, 0, time.UTC),
				time.Date(2026, 11, 1, 6, 10, 0, 0, time.UTC),
			},
		},
		{
			name:       "hourly sequence",
			expression: "0 * * * *",
			after:      time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC), // 00:00 EDT
			want: []time.Time{
				time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC), // 01:00 EDT
				time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC), // 01:00 EST
				time.Date(2026, 11, 1, 7, 0, 0, 0, time.UTC), // 02:00 EST
			},
		},
	}
	for _, tc := range sequences {
		t.Run(tc.name, func(t *testing.T) {
			after := tc.after
			for _, want := range tc.want {
				got := mustNext(t, tc.expression, "America/New_York", after)
				if !got.Equal(want) {
					t.Fatalf("next after %s = %s, want %s", after, got, want)
				}
				after = got
			}
		})
	}

	// A sub-hour fold: Lord Howe falls back 2026-04-05 02:00+11:00 to
	// 01:30+10:30, so 01:30-01:59 repeat for thirty minutes. The
	// every-minute cadence continues into the second pass.
	after := time.Date(2026, 4, 4, 14, 59, 0, 0, time.UTC) // Apr 5 01:59+11:00, first pass
	for _, want := range []time.Time{
		time.Date(2026, 4, 4, 15, 0, 0, 0, time.UTC),  // Apr 5 01:30+10:30, second pass
		time.Date(2026, 4, 4, 15, 1, 0, 0, time.UTC),  // Apr 5 01:31+10:30
		time.Date(2026, 4, 4, 15, 29, 0, 0, time.UTC), // Apr 5 01:59+10:30
		time.Date(2026, 4, 4, 15, 30, 0, 0, time.UTC), // Apr 5 02:00+10:30
	} {
		// Step through every minute of the second pass.
		for after.Add(time.Minute).Before(want) {
			after = mustNext(t, "* * * * *", "Australia/Lord_Howe", after)
		}
		got := mustNext(t, "* * * * *", "Australia/Lord_Howe", after)
		if !got.Equal(want) {
			t.Fatalf("next after %s = %s, want %s", after, got, want)
		}
		after = got
	}

	// An ambiguous interval crossing midnight: America/Goose_Bay fell
	// back 2010-11-07 00:01 ADT (-03:00) to 23:01 AST (-04:00) on
	// November 6, so 23:01-23:59 on November 6 and 00:00 on November 7
	// repeat, and the two wall dates overlap in instant order: Nov 7
	// 00:00 first-fold (03:00Z) precedes Nov 6 23:01 second-fold
	// (03:01Z). The earliest instant across both dates wins, so the
	// every-minute cadence runs straight through the fold with no
	// skipped or repeated minute.
	for _, tc := range []struct {
		after time.Time
		want  time.Time
	}{
		// Nov 6 23:59-03:00, first pass; next is Nov 7 00:00-03:00,
		// first pass, not Nov 6 23:01-04:00, second pass.
		{time.Date(2010, 11, 7, 2, 59, 0, 0, time.UTC), time.Date(2010, 11, 7, 3, 0, 0, 0, time.UTC)},
		// Nov 7 00:00-03:00, first pass; next is Nov 6 23:01-04:00,
		// second pass, on the previous wall date.
		{time.Date(2010, 11, 7, 3, 0, 0, 0, time.UTC), time.Date(2010, 11, 7, 3, 1, 0, 0, time.UTC)},
		// Nov 6 23:59-04:00, second pass; next is Nov 7 00:00-04:00,
		// second pass.
		{time.Date(2010, 11, 7, 3, 59, 0, 0, time.UTC), time.Date(2010, 11, 7, 4, 0, 0, 0, time.UTC)},
	} {
		got := mustNext(t, "* * * * *", "America/Goose_Bay", tc.after)
		if !got.Equal(tc.want) {
			t.Errorf("midnight-crossing fold next after %s = %s, want %s", tc.after, got, tc.want)
		}
	}
}

// TestNextTransitionEdgeZones covers zones whose transitions break
// instant-stepping searches: sub-hour shifts (Lord Howe, Chatham),
// multi-hour shifts (Troll), midnight transitions (Beirut, Cairo) and a
// full skipped day (Apia). Expected values are UTC; comments give the
// local wall time and offset of the occurrence.
func TestNextTransitionEdgeZones(t *testing.T) {
	utc := time.UTC
	tests := []struct {
		name       string
		expression string
		timezone   string
		after      time.Time
		want       time.Time
	}{
		{
			// Chatham falls back 2026-04-05 03:45+13:45 to 02:45+12:45,
			// so 03:00 is ambiguous; the anchor sits in its second pass
			// and the occurrence is the next day, not the second fold.
			name:       "chatham fall back anchor in second fold",
			expression: "0 3 * * *",
			timezone:   "Pacific/Chatham",
			after:      time.Date(2026, 4, 4, 14, 0, 0, 0, utc),
			want:       time.Date(2026, 4, 5, 14, 15, 0, 0, utc), // Apr 6 03:00+12:45
		},
		{
			// Chatham springs forward 2026-09-27 02:45+12:45 to
			// 03:45+13:45, so 03:00 does not occur that day.
			name:       "chatham spring forward gap",
			expression: "0 3 * * *",
			timezone:   "Pacific/Chatham",
			after:      time.Date(2026, 9, 26, 12, 0, 0, 0, utc),
			want:       time.Date(2026, 9, 27, 13, 15, 0, 0, utc), // Sep 28 03:00+13:45
		},
		{
			// Lord Howe springs forward 2026-10-04 02:00+10:30 to
			// 02:30+11:00; 01:30 that day is just before the anchor.
			name:       "lord howe spring forward after occurrence",
			expression: "30 1 * * *",
			timezone:   "Australia/Lord_Howe",
			after:      time.Date(2026, 10, 3, 15, 3, 0, 0, utc),
			want:       time.Date(2026, 10, 4, 14, 30, 0, 0, utc), // Oct 5 01:30+11:00
		},
		{
			name:       "lord howe spring forward gap",
			expression: "15 2 * * *",
			timezone:   "Australia/Lord_Howe",
			after:      time.Date(2026, 10, 3, 14, 0, 0, 0, utc),
			want:       time.Date(2026, 10, 4, 15, 15, 0, 0, utc), // Oct 5 02:15+11:00
		},
		{
			// Lord Howe falls back 2026-04-05 02:00+11:00 to
			// 01:30+10:30; the anchor is after Apr 4 03:00 local.
			name:       "lord howe fall back",
			expression: "0 3 * * *",
			timezone:   "Australia/Lord_Howe",
			after:      time.Date(2026, 4, 3, 16, 28, 0, 0, utc),
			want:       time.Date(2026, 4, 4, 16, 30, 0, 0, utc), // Apr 5 03:00+10:30
		},
		{
			name:       "lord howe fall back anchor in second fold",
			expression: "45 1 * * *",
			timezone:   "Australia/Lord_Howe",
			after:      time.Date(2026, 4, 4, 15, 0, 0, 0, utc),
			want:       time.Date(2026, 4, 5, 15, 15, 0, 0, utc), // Apr 6 01:45+10:30
		},
		{
			// Beirut springs forward 2026-03-29 00:00+02:00 to
			// 01:00+03:00, so 01:30 that day is after the gap.
			name:       "beirut midnight spring forward",
			expression: "30 1 29 3 *",
			timezone:   "Asia/Beirut",
			after:      time.Date(2026, 3, 25, 22, 0, 0, 0, utc),
			want:       time.Date(2026, 3, 28, 22, 30, 0, 0, utc), // Mar 29 01:30+03:00
		},
		{
			name:       "beirut midnight spring forward gap",
			expression: "30 0 * * *",
			timezone:   "Asia/Beirut",
			after:      time.Date(2026, 3, 28, 21, 0, 0, 0, utc),
			want:       time.Date(2026, 3, 29, 21, 30, 0, 0, utc), // Mar 30 00:30+03:00
		},
		{
			// Beirut falls back 2026-10-25 00:00+03:00 to
			// 2026-10-24 23:00+02:00, so 23:30 on Oct 24 is ambiguous
			// and the anchor is after its first pass.
			name:       "beirut midnight fall back",
			expression: "30 23 * * *",
			timezone:   "Asia/Beirut",
			after:      time.Date(2026, 10, 24, 20, 45, 0, 0, utc),
			want:       time.Date(2026, 10, 25, 21, 30, 0, 0, utc), // Oct 25 23:30+02:00
		},
		{
			// Cairo springs forward 2026-04-24 00:00+02:00 to
			// 01:00+03:00, so 00:30 does not occur that day.
			name:       "cairo midnight spring forward gap",
			expression: "30 0 * * *",
			timezone:   "Africa/Cairo",
			after:      time.Date(2026, 4, 23, 21, 0, 0, 0, utc),
			want:       time.Date(2026, 4, 24, 21, 30, 0, 0, utc), // Apr 25 00:30+03:00
		},
		{
			// Cairo falls back 2026-10-29 24:00+03:00 to 23:00+02:00,
			// so 23:30 on Oct 29 is ambiguous and the anchor is after
			// its first pass.
			name:       "cairo fall back anchor in second fold",
			expression: "30 23 * * *",
			timezone:   "Africa/Cairo",
			after:      time.Date(2026, 10, 29, 20, 45, 0, 0, utc),
			want:       time.Date(2026, 10, 30, 21, 30, 0, 0, utc), // Oct 30 23:30+02:00
		},
		{
			// Troll falls back 2026-10-25 03:00+02:00 to 01:00+00:00;
			// 02:00 runs at its first instant, in the +02:00 pass.
			name:       "troll two hour fall back first fold",
			expression: "0 2 * * *",
			timezone:   "Antarctica/Troll",
			after:      time.Date(2026, 10, 24, 23, 40, 0, 0, utc),
			want:       time.Date(2026, 10, 25, 0, 0, 0, 0, utc), // Oct 25 02:00+02:00
		},
		{
			name:       "troll two hour fall back anchor in second fold",
			expression: "0 2 * * *",
			timezone:   "Antarctica/Troll",
			after:      time.Date(2026, 10, 25, 1, 30, 0, 0, utc),
			want:       time.Date(2026, 10, 26, 2, 0, 0, 0, utc), // Oct 26 02:00+00:00
		},
		{
			// Troll springs forward 2026-03-29 01:00+00:00 to
			// 03:00+02:00, so 02:00 does not occur that day.
			name:       "troll two hour spring forward gap",
			expression: "0 2 * * *",
			timezone:   "Antarctica/Troll",
			after:      time.Date(2026, 3, 28, 12, 0, 0, 0, utc),
			want:       time.Date(2026, 3, 30, 0, 0, 0, 0, utc), // Mar 30 02:00+02:00
		},
		{
			// Apia skipped 2011-12-30 entirely, jumping from
			// 2011-12-29 24:00-10:00 to 2011-12-31 00:00+14:00.
			name:       "apia skipped day december 31",
			expression: "0 0 31 12 *",
			timezone:   "Pacific/Apia",
			after:      time.Date(2011, 12, 1, 0, 0, 0, 0, utc),
			want:       time.Date(2011, 12, 30, 10, 0, 0, 0, utc), // Dec 31 00:00+14:00
		},
		{
			name:       "apia daily across skipped day",
			expression: "0 0 * * *",
			timezone:   "Pacific/Apia",
			after:      time.Date(2011, 12, 29, 12, 0, 0, 0, utc),
			want:       time.Date(2011, 12, 30, 10, 0, 0, 0, utc), // Dec 31 00:00+14:00
		},
		{
			name:       "apia skipped date waits a year",
			expression: "0 0 30 12 *",
			timezone:   "Pacific/Apia",
			after:      time.Date(2011, 12, 1, 0, 0, 0, 0, utc),
			want:       time.Date(2012, 12, 29, 10, 0, 0, 0, utc), // Dec 30 2012 00:00+14:00
		},
		{
			name:       "new york every minute across spring forward",
			expression: "* * * * *",
			timezone:   "America/New_York",
			after:      time.Date(2026, 3, 8, 6, 59, 0, 0, utc), // 01:59 EST
			want:       time.Date(2026, 3, 8, 7, 0, 0, 0, utc),  // 03:00 EDT
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mustNext(t, tc.expression, tc.timezone, tc.after)
			if !got.Equal(tc.want) {
				t.Fatalf("next = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestNextAllGapHourNeverOccurs pins a schedule whose matching hour
// falls in a daylight-saving gap every year: Australia/Sydney springs
// forward 02:00 to 03:00 on the first Sunday of October, which is
// exactly the date "* 2 1-7 10 */7" selects (the stepped day-of-week
// star ANDs with day-of-month 1-7, giving Sundays only). No minute of
// hour 2 ever occurs under current rules, so ValidateAt and NextAfter
// walk the full horizon and report ErrNoOccurrence, while Parse still
// succeeds: the predicate is satisfiable, the gap is rule-dependent.
// The neighboring wall times pin the transition
// boundaries: 03:00 on that Sunday is the transition instant itself,
// and 02:30 on the first Sunday of April, when Sydney falls back
// 03:00 to 02:00, occurs at its first (daylight) instant.
func TestNextAllGapHourNeverOccurs(t *testing.T) {
	schedule, err := wallcron.Parse("* 2 1-7 10 */7", "Australia/Sydney")
	if err != nil {
		t.Fatalf("Parse all-gap hour: %v, want success (Parse does not check occurrence)", err)
	}
	// The dates match; the hour is what the spring-forward gap swallows,
	// so the ValidateAt error must name the timezone and point at the
	// scheduled time as well as the date fields.
	err = schedule.ValidateAt(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	wantMessage := "wallcron: no occurrence: cron expression \"* 2 1-7 10 */7\" has no occurrence within the search horizon after 2026-01-01T00:00:00Z in timezone Australia/Sydney; " +
		"check the scheduled time as well as the day-of-month and month fields"
	if err == nil || err.Error() != wantMessage {
		t.Errorf("ValidateAt all-gap hour error = %v, want %q", err, wantMessage)
	}
	if !errors.Is(err, wallcron.ErrNoOccurrence) {
		t.Errorf("ValidateAt all-gap hour error = %v, want ErrNoOccurrence", err)
	}
	if _, err := wallcron.NextAfter("* 2 1-7 10 */7", "Australia/Sydney", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); !errors.Is(err, wallcron.ErrNoOccurrence) {
		t.Errorf("NextAfter all-gap hour error = %v, want ErrNoOccurrence", err)
	}
	if got := schedule.Next(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); !got.IsZero() {
		t.Errorf("Next all-gap hour = %s, want zero time", got)
	}
	// 2026-10-04 is the first Sunday of October 2026; 03:00 AEDT is
	// the spring-forward transition instant.
	got := mustNext(t, "0 3 1-7 10 */7", "Australia/Sydney", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if want := time.Date(2026, 10, 3, 16, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("next after gap = %s, want %s (Oct 4 03:00+11:00)", got, want)
	}
	// 2026-04-05 is the first Sunday of April 2026; 02:30 is
	// ambiguous and runs at its first instant, in AEDT.
	got = mustNext(t, "30 2 1-7 4 */7", "Australia/Sydney", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if want := time.Date(2026, 4, 4, 15, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("next in fold = %s, want %s (Apr 5 02:30+11:00)", got, want)
	}
}

// TestNextOffsetSegmentEdgeCases covers the offset-segment resolution
// behind Next where it is easiest to get wrong: transitions only days
// apart, dateline moves that skip or repeat a whole date with offsets
// far from UTC, and a midnight schedule across a spring-forward day.
// Every fixture zone is canonical in the catalog profile
// (data/timezones.json), so the expectations hold under both the host
// zoneinfo and a catalog-profile tzdata build: the profile compiles
// canonical zones with zic -b fat and no -r truncation, keeping the
// pre-1970 Manila and Metlakatla transitions, while merged-name
// history such as Africa/Freetown in 1939 exists only in backzone,
// which the catalog profile does not include (and Freetown
// canonicalizes to Africa/Abidjan).
func TestNextOffsetSegmentEdgeCases(t *testing.T) {
	utc := time.UTC
	tests := []struct {
		name       string
		expression string
		timezone   string
		after      time.Time
		want       time.Time
		// wantLocal, when set, is the expected wall time in the
		// schedule timezone instead of an exact UTC instant, for
		// fixtures whose historical offset seconds differ between
		// tzdata vintages shipped with different Go releases.
		wantLocal string
	}{
		{
			// America/Boa_Vista sprang forward -04:00 to -03:00 on
			// 2000-10-08 at 04:00Z, skipping 00:00-00:59 local, then
			// fell back a week later when the change was undone.
			// The first occurring selected minute that day is
			// 01:00, at the transition instant.
			name:       "boa vista gap hour skipped",
			expression: "* 0,1 8 10 *",
			timezone:   "America/Boa_Vista",
			after:      time.Date(2000, 10, 7, 12, 0, 0, 0, utc),
			want:       time.Date(2000, 10, 8, 4, 0, 0, 0, utc), // Oct 8 01:00-03:00
		},
		{
			// The return transition on 2000-10-15 repeats
			// 23:00-23:59 on 2000-10-14; 23:30 runs at its first
			// instant, in daylight time.
			name:       "boa vista fold first instant",
			expression: "30 23 14 10 *",
			timezone:   "America/Boa_Vista",
			after:      time.Date(2000, 10, 10, 12, 0, 0, 0, utc),
			want:       time.Date(2000, 10, 15, 2, 30, 0, 0, utc), // Oct 14 23:30-03:00
		},
		{
			// Asia/Manila crossed the dateline at the end of 1844,
			// skipping 1844-12-31 entirely, so December 31 waits a
			// year. The exact UTC instant depends on the historical
			// offset seconds in the runtime tzdata (newer data has
			// +08:03:52, the data bundled with Go 1.23 has +08:04:00),
			// so assert the local wall time instead.
			name:       "manila skipped date waits a year",
			expression: "0 0 31 12 *",
			timezone:   "Asia/Manila",
			after:      time.Date(1844, 12, 1, 0, 0, 0, 0, utc),
			wantLocal:  "1845-12-31 00:00:00",
		},
		{
			// America/Metlakatla crossed the other way in 1867,
			// from +15:13:42 to -08:46:18, repeating 1867-10-19;
			// midnight runs at its first instant.
			name:       "metlakatla repeated date first instant",
			expression: "0 0 19 10 *",
			timezone:   "America/Metlakatla",
			after:      time.Date(1867, 10, 1, 0, 0, 0, 0, utc),
			want:       time.Date(1867, 10, 18, 8, 46, 18, 0, utc), // Oct 19 00:00+15:13:42
		},
		{
			// America/Winnipeg springs forward 02:00 to 03:00 on
			// 2026-03-08; midnight that day is still standard time
			// and the next midnight is daylight time.
			name:       "winnipeg midnight on spring forward day",
			expression: "0 0 * * *",
			timezone:   "America/Winnipeg",
			after:      time.Date(2026, 3, 7, 12, 0, 0, 0, utc),
			want:       time.Date(2026, 3, 8, 6, 0, 0, 0, utc), // Mar 8 00:00-06:00
		},
		{
			name:       "winnipeg midnight after spring forward",
			expression: "0 0 * * *",
			timezone:   "America/Winnipeg",
			after:      time.Date(2026, 3, 8, 6, 0, 0, 0, utc),
			want:       time.Date(2026, 3, 9, 5, 0, 0, 0, utc), // Mar 9 00:00-05:00
		},
		{
			name:       "winnipeg gap hour skipped",
			expression: "30 2 * * *",
			timezone:   "America/Winnipeg",
			after:      time.Date(2026, 3, 7, 12, 0, 0, 0, utc),
			want:       time.Date(2026, 3, 9, 7, 30, 0, 0, utc), // Mar 9 02:30-05:00
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mustNext(t, tc.expression, tc.timezone, tc.after)
			if tc.wantLocal != "" && !tc.want.IsZero() {
				t.Fatalf("fixture sets both want and wantLocal")
			}
			if tc.wantLocal != "" {
				if got.Nanosecond() != 0 {
					t.Fatalf("next = %s, want whole seconds", got)
				}
				location, err := time.LoadLocation(tc.timezone)
				if err != nil {
					t.Fatalf("LoadLocation(%q): %v", tc.timezone, err)
				}
				if local := got.In(location).Format("2006-01-02 15:04:05"); local != tc.wantLocal {
					t.Fatalf("next local = %s, want %s (next = %s)", local, tc.wantLocal, got)
				}
				return
			}
			if !got.Equal(tc.want) {
				t.Fatalf("next = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestImpossibleDatesParseButDoNotOccur pins the deterministic Parse
// split: calendar-impossible dates parse and canonicalize, and the
// anchored checks (ValidateAt, NextAfter) report ErrNoOccurrence.
func TestImpossibleDatesParseButDoNotOccur(t *testing.T) {
	after := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, expression := range []string{
		"0 0 30 2 *",
		"0 0 31 2 *",
		"0 0 31 4 *",
		"0 0 31 6 *",
		"0 0 30,31 2 *",
		"0 0 31 4,6,9,11 *",
		// A stepped day-of-week star carries the star bit, so these AND
		// with the impossible day-of-month instead of being rescued by
		// the OR rule.
		"0 0 31 4 */2",
		"0 0 30 2 */7",
		"0 0 31 4,6,9,11 */3",
	} {
		schedule, err := wallcron.Parse(expression, "UTC")
		if err != nil {
			t.Errorf("Parse(%q): %v, want success (Parse does not check occurrence)", expression, err)
			continue
		}
		if err := schedule.ValidateAt(after); !errors.Is(err, wallcron.ErrNoOccurrence) {
			t.Errorf("ValidateAt(%q) error = %v, want ErrNoOccurrence", expression, err)
		}
		if _, err := wallcron.NextAfter(expression, "UTC", after); !errors.Is(err, wallcron.ErrNoOccurrence) {
			t.Errorf("NextAfter(%q) error = %v, want ErrNoOccurrence", expression, err)
		}
	}

	// February 29 occurs (including pinned to a weekday by a stepped
	// star, however sparse), and the day-of-month/day-of-week OR rule
	// rescues an impossible day-of-month when both day fields are
	// restricted, including a restricted spelling of a stepped set.
	for _, expression := range []string{"0 0 29 2 *", "0 0 29 2 */7", "0 0 31 4 1", "0 0 30 2 1", "0 0 31 4 0,2,4,6"} {
		schedule, err := wallcron.Parse(expression, "UTC")
		if err != nil {
			t.Errorf("Parse(%q): %v, want success", expression, err)
			continue
		}
		if err := schedule.ValidateAt(after); err != nil {
			t.Errorf("ValidateAt(%q): %v, want success", expression, err)
		}
	}
	// 2026-04-06 is the first Monday of April 2026.
	got := mustNext(t, "0 0 31 4 1", "UTC", time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC))
	if want := time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("OR-rescued next = %s, want %s", got, want)
	}
	// The restricted Sunday/Tuesday/Thursday/Saturday set OR-rescues
	// April 31 as well: 2026-04-02 is the first such day in April 2026.
	got = mustNext(t, "0 0 31 4 0,2,4,6", "UTC", time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC))
	if want := time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("OR-rescued stepped-set next = %s, want %s", got, want)
	}
}

func TestNextAfterRejectsInvalidSchedule(t *testing.T) {
	after := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ expression, timezone string }{
		{"not a cron expression", "UTC"},
		{"60 * * * *", "UTC"},
		{"0 9 * * *", "Mars/Olympus"},
	} {
		next, err := wallcron.NextAfter(tc.expression, tc.timezone, after)
		if err == nil {
			t.Errorf("NextAfter(%q, %q) succeeded, want error", tc.expression, tc.timezone)
		}
		if !next.IsZero() {
			t.Errorf("NextAfter(%q, %q) = %s, want zero time on error", tc.expression, tc.timezone, next)
		}
	}
}

// TestSentinelErrors pins the five sentinels: every error wraps exactly
// one of them, so callers can distinguish a malformed expression, an
// unknown timezone, unavailable runtime timezone data, no occurrence
// within the horizon, and a malformed serialized schedule with
// errors.Is.
func TestSentinelErrors(t *testing.T) {
	after := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	sentinels := []error{
		wallcron.ErrInvalidExpression,
		wallcron.ErrInvalidTimezone,
		wallcron.ErrTimezoneUnavailable,
		wallcron.ErrNoOccurrence,
		wallcron.ErrInvalidSchedule,
	}
	checkExactlyOne := func(err, want error) {
		t.Helper()
		if err == nil {
			t.Errorf("error = nil, want %v", want)
			return
		}
		for _, sentinel := range sentinels {
			if errors.Is(err, sentinel) != errors.Is(sentinel, want) {
				t.Errorf("error %v: errors.Is(%v) = %v, want only %v", err, sentinel, errors.Is(err, sentinel), want)
			}
		}
	}
	for _, tc := range []struct{ expression, timezone string }{
		{"0 0 30 2 *", "UTC"},
		{"0 0 31 4 *", "UTC"},
		// The date matches; the hour always falls in the
		// spring-forward gap.
		{"* 2 1-7 10 */7", "Australia/Sydney"},
	} {
		// Parse is deterministic and does not check occurrence.
		schedule, err := wallcron.Parse(tc.expression, tc.timezone)
		if err != nil {
			t.Errorf("Parse(%q, %q): %v, want success", tc.expression, tc.timezone, err)
			continue
		}
		checkExactlyOne(schedule.ValidateAt(after), wallcron.ErrNoOccurrence)
		next, err := wallcron.NextAfter(tc.expression, tc.timezone, after)
		checkExactlyOne(err, wallcron.ErrNoOccurrence)
		if !next.IsZero() {
			t.Errorf("NextAfter(%q, %q) = %s, want zero time on error", tc.expression, tc.timezone, next)
		}
	}
	for _, tc := range []struct {
		expression, timezone string
		want                 error
	}{
		{"not a cron expression", "UTC", wallcron.ErrInvalidExpression},
		{"60 * * * *", "UTC", wallcron.ErrInvalidExpression},
		{"0 0 * * 8", "UTC", wallcron.ErrInvalidExpression},
		{"", "UTC", wallcron.ErrInvalidExpression},
		{"@every 1h", "UTC", wallcron.ErrInvalidExpression},
		{"0 9 * * *", "Mars/Olympus", wallcron.ErrInvalidTimezone},
		{"0 9 * * *", "mars/olympus", wallcron.ErrInvalidTimezone},
		{"0 9 * * *", "Local", wallcron.ErrInvalidTimezone},
	} {
		_, err := wallcron.Parse(tc.expression, tc.timezone)
		checkExactlyOne(err, tc.want)
		_, err = wallcron.NextAfter(tc.expression, tc.timezone, after)
		checkExactlyOne(err, tc.want)
		_, err = wallcron.Canonical(tc.expression, tc.timezone)
		checkExactlyOne(err, tc.want)
	}
	var loaded wallcron.Schedule
	checkExactlyOne(loaded.UnmarshalJSON([]byte(`null`)), wallcron.ErrInvalidSchedule)
	checkExactlyOne(loaded.UnmarshalText([]byte(`@daily UTC`)), wallcron.ErrInvalidSchedule)
	// Canonical does not check occurrence, so a never-occurring
	// schedule still canonicalizes without the sentinel.
	if _, err := wallcron.Canonical("0 0 30 2 *", "UTC"); err != nil {
		t.Errorf("Canonical never-occurring: %v, want success", err)
	}
}

// TestParseDeterministic pins the split stored schedules rely on:
// deterministic validation (grammar, limits, timezone canonicalization,
// normalization) runs in Parse, but a schedule with no occurrence
// parses, so a caller can identify a recorded schedule before deciding
// whether the anchored occurrence check applies.
func TestParseDeterministic(t *testing.T) {
	for _, tc := range []struct{ expression, timezone string }{
		{"0 0 30 2 *", "UTC"},
		{"0 0 31 4 *", "UTC"},
		// The date matches; the hour always falls in the
		// spring-forward gap.
		{"* 2 1-7 10 */7", "Australia/Sydney"},
	} {
		schedule, err := wallcron.Parse(tc.expression, tc.timezone)
		if err != nil {
			t.Errorf("Parse(%q, %q): %v, want success", tc.expression, tc.timezone, err)
			continue
		}
		if schedule.Expression() != tc.expression || schedule.Timezone() != tc.timezone {
			t.Errorf("Parse(%q, %q) = (%q, %q), want the normalized pair unchanged",
				tc.expression, tc.timezone, schedule.Expression(), schedule.Timezone())
		}
	}

	schedule, err := wallcron.Parse("  0   0 30 2 * ", "etc/utc")
	if err != nil {
		t.Fatalf("Parse(padded impossible schedule): %v", err)
	}
	if schedule.Expression() != "0 0 30 2 *" || schedule.Timezone() != "UTC" {
		t.Errorf("normalized = (%q, %q), want (%q, %q)", schedule.Expression(), schedule.Timezone(), "0 0 30 2 *", "UTC")
	}

	for _, tc := range []struct{ expression, timezone string }{
		{"? * * * *", "UTC"},
		{"*/10001 * * * *", "UTC"},
		{"0 9 * * *", "Mars/Olympus"},
		{"0 9 * * *", "Local"},
	} {
		if _, err := wallcron.Parse(tc.expression, tc.timezone); err == nil || errors.Is(err, wallcron.ErrNoOccurrence) {
			t.Errorf("Parse(%q, %q) error = %v, want a deterministic validation error", tc.expression, tc.timezone, err)
		}
	}
}

func TestNextLeapDayAcrossNonLeapCentury(t *testing.T) {
	// 2100 is not a leap year, so after 2096 the next February 29 is 2104,
	// eight years out.
	for _, after := range []time.Time{
		time.Date(2096, 2, 29, 0, 0, 0, 0, time.UTC),
		time.Date(2096, 3, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2099, 12, 31, 0, 0, 0, 0, time.UTC),
	} {
		got := mustNext(t, "0 0 29 2 *", "UTC", after)
		if want := time.Date(2104, 2, 29, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
			t.Errorf("next after %s = %s, want %s", after, got, want)
		}
	}
}

func TestParseStrictnessParity(t *testing.T) {
	rejects := []string{
		"? * * * *",
		"0 0 ? * *",
		"0 0 * * ?",
		"?/2 * * * *",
		"+5 * * * *",
		"5 +5 * * *",
		"1,,2 * * * *",
		",1 * * * *",
		"1, * * * *",
		"*-5 * * * *",
		"*/10001 * * * *",
		"*/99999999999999999999 * * * *",
		"@DAILY",
		"@Daily",
		"@daily extra",
		"JAN * * * *",
		"0 0 * * FOO",
		"5-1 * * * *",
		"0 0 * * SAT-SUN",
		"1/2/3 * * * *",
		"/2 * * * *",
		"*/ * * * *",
		"-5 * * * *",
		"5- * * * *",
	}
	for _, expression := range rejects {
		if _, err := wallcron.Parse(expression, "UTC"); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", expression)
		}
	}
	for _, expression := range []string{"*/10000 * * * *", "*/0002 * * * *", "0 0 * * SUN-SAT", "0 0 * jan mon"} {
		if _, err := wallcron.Parse(expression, "UTC"); err != nil {
			t.Errorf("Parse(%q): %v, want success", expression, err)
		}
	}
}

func TestCanonicalEquivalence(t *testing.T) {
	equivalent := [][2][2]string{
		{{"@daily", ""}, {"0 0 * * *", "UTC"}},
		{{"@daily", "Etc/UTC"}, {"0 0 * * *", "UTC"}},
		{{"@midnight", "GMT"}, {"0 0 * * *", "UCT"}},
		{{"@weekly", "UTC"}, {"0 0 * * SUN", "Etc/GMT"}},
		{{"0 0 * * MON", "UTC"}, {"0 0 * * 1", "UTC"}},
		{{"00 00 * * *", "UTC"}, {"0 0 * * *", "UTC"}},
		{{"30,0 * * * *", "UTC"}, {"0,30 * * * *", "UTC"}},
		{{"*/15 * * * *", "UTC"}, {"0,15,30,45 * * * *", "UTC"}},
		{{"0 0 */1 * 1", "UTC"}, {"0 0 * * 1", "UTC"}},
		{{"0 9 * * MON-FRI", "UTC"}, {"0 9 * * 1-5", "UTC"}},
		{{"0 0 1 JAN *", "UTC"}, {"0 0 1 1 *", "UTC"}},
		{{"0 0 * * *", "US/Eastern"}, {"0 0 * * *", "America/New_York"}},
		{{"0 0 * * *", "Asia/Calcutta"}, {"0 0 * * *", "Asia/Kolkata"}},
		// Merged names are links in the catalog profile, so
		// an alias-only respelling is the same schedule: Accra and
		// Abidjan share one canonical key, as do Oslo and Berlin.
		{{"0 0 * * *", "Africa/Accra"}, {"0 0 * * *", "Africa/Abidjan"}},
		{{"0 0 * * *", "Africa/Freetown"}, {"@midnight", "Africa/Abidjan"}},
		{{"0 0 * * *", "Europe/Oslo"}, {"0 0 * * *", "Europe/Berlin"}},
		{{"0 0 */2 * *", "UTC"}, {"0 0 1-31/2 * *", "UTC"}},
		{{"2/15 * * * *", "UTC"}, {"2,17,32,47 * * * *", "UTC"}},
		// All-covering day sets collapse to the unrestricted predicate.
		{{"0 0 1-31 * *", "UTC"}, {"@daily", "UTC"}},
		{{"0 0 * * 0-6", "UTC"}, {"0 0 * * *", "UTC"}},
		{{"0 0 * * SUN-SAT", "UTC"}, {"@midnight", "UTC"}},
		// Which of the minute/hour fields carries the star bit does
		// not matter, only the combined fold mode: both of these
		// fire at both folds with full value sets.
		{{"*/1 0-23 * * *", "America/New_York"}, {"0-59 */1 * * *", "America/New_York"}},
		// UTC never folds, so the fold mode is normalized away
		// there: a star spelling and the fixed spelling of the same
		// value set fire at the same instants and compare equal,
		// including through aliases that canonicalize to UTC.
		{{"* * * * *", "UTC"}, {"0-59 0-23 * * *", "UTC"}},
		{{"0 * * * *", "UTC"}, {"0 0-23 * * *", "UTC"}},
		{{"*/1 0 * * *", "Etc/UTC"}, {"0-59 0 * * *", "UTC"}},
		{{"@hourly", ""}, {"0 0-23 * * *", "GMT"}},
		{{"*/15 1 * * *", "utc"}, {"0,15,30,45 1 * * *", "UTC"}},
		{{"0 * * * *", "america/new_york"}, {"@hourly", "America/New_York"}},
		{{"0 0 * * *", "etc/utc"}, {"@daily", "utc"}},
		{{"0 0 * * *", "US/EASTERN"}, {"0 0 * * *", "America/New_York"}},
		// Day-of-week 7 canonicalizes to Sunday 0.
		{{"0 0 * * 7", "UTC"}, {"0 0 * * SUN", "UTC"}},
		{{"0 0 * * 5-7", "UTC"}, {"0 0 * * FRI,SAT,SUN", "UTC"}},
		{{"0 0 * * 0-7", "UTC"}, {"0 0 * * *", "UTC"}},
		{{"0 0 * * 7-7", "UTC"}, {"0 0 * * 0", "UTC"}},
		{{"0 0 * * 7/2", "UTC"}, {"0 0 * * SUN/2", "UTC"}},
		{{"0 0 * * 5-7/2", "UTC"}, {"0 0 * * 5,0", "UTC"}},
		{{"*/1 */1 */1 */1 */1", "UTC"}, {"* * * * *", "UTC"}},
		{{"0 0 * JAN-DEC *", "UTC"}, {"0 0 * * *", "UTC"}},
		// OR simplifications: a covering day-of-month or a full
		// day-of-week makes the day predicate unrestricted.
		{{"0 0 1-31 * MON", "UTC"}, {"0 0 * * *", "UTC"}},
		{{"0 0 13 * SUN-SAT", "UTC"}, {"0 0 * * *", "UTC"}},
		// Covering is judged against the selected months: 1-29 covers
		// February (including leap day), 1-30 covers April, and values
		// that never exist in the selected months are dropped.
		{{"0 0 1-29 2 *", "UTC"}, {"0 0 * 2 *", "UTC"}},
		{{"0 0 1-31 2 *", "UTC"}, {"0 0 * 2 *", "UTC"}},
		{{"0 0 1-30 4 *", "UTC"}, {"0 0 * 4 *", "UTC"}},
		{{"0 0 30,31 4 *", "UTC"}, {"0 0 30 4 *", "UTC"}},
		{{"0 0 30,31 4 MON", "UTC"}, {"0 0 30 4 MON", "UTC"}},
		// An impossible day-of-month in OR mode leaves the weekday
		// predicate; in AND mode an impossible month is dropped.
		{{"0 0 31 4 MON", "UTC"}, {"0 0 * 4 MON", "UTC"}},
		{{"0 0 30 2 MON", "UTC"}, {"0 0 * 2 MON", "UTC"}},
		{{"0 0 31 2,4 MON", "UTC"}, {"0 0 * 2,4 MON", "UTC"}},
		{{"0 0 31 1,4 *", "UTC"}, {"0 0 31 1 *", "UTC"}},
		{{"0 0 30 2,4 *", "UTC"}, {"0 0 30 4 *", "UTC"}},
		// Stepped-star AND predicates: which day field carries the star
		// bit does not matter, only the value sets.
		{{"0 0 */2 * MON", "UTC"}, {"0 0 */2 * 1", "UTC"}},
		{{"0 0 */2 * */2", "UTC"}, {"0 0 */2 * 0,2,4,6", "UTC"}},
		{{"0 0 */2,15 * MON", "UTC"}, {"0 0 */2 * MON", "UTC"}},
		// A day predicate matching no date is "never" whatever the
		// time fields say.
		{{"0 0 31 4 *", "UTC"}, {"30 1 30 2 *", "UTC"}},
		{{"0 0 31 4 */2", "UTC"}, {"0 0 30 2 *", "UTC"}},
		// Fold mode is irrelevant when the day predicate never
		// matches: neither schedule has any firing instant.
		{{"* * 31 4 *", "UTC"}, {"0 0 30 2 *", "UTC"}},
	}
	for _, pair := range equivalent {
		a, err := wallcron.Canonical(pair[0][0], pair[0][1])
		if err != nil {
			t.Fatalf("Canonical(%q, %q): %v", pair[0][0], pair[0][1], err)
		}
		b, err := wallcron.Canonical(pair[1][0], pair[1][1])
		if err != nil {
			t.Fatalf("Canonical(%q, %q): %v", pair[1][0], pair[1][1], err)
		}
		if a != b {
			t.Errorf("Canonical(%q, %q) = %q, Canonical(%q, %q) = %q, want equal", pair[0][0], pair[0][1], a, pair[1][0], pair[1][1], b)
		}
	}

	distinct := [][2]string{
		// A stepped day-of-week range through 7 adds Sunday that
		// the single-value step does not have.
		{"0 0 * * 1-7/2", "0 0 * * 1/2"},
		// Restricted day-of-month covering every day ORs with the weekday,
		// so it runs daily, unlike the star form which runs Mondays only.
		{"0 0 1-31 * 1", "0 0 * * 1"},
		{"0 0 * * */2", "0 0 * * *"},
		{"0 0 13 * FRI", "0 0 13 * *"},
		{"@daily", "@hourly"},
		{"0 0 * * MON", "0 0 * * TUE"},
		// Identical value sets, different day rule: stepped-star AND
		// (odd-date Mondays) versus restricted OR (odd dates or
		// Mondays), and a star item that does not start its field.
		{"0 0 */2 * MON", "0 0 1-31/2 * MON"},
		{"0 0 */2 * MON", "0 0 15,*/2 * MON"},
		{"0 0 13 * */2", "0 0 13 * 0,2,4,6"},
		// Covering February is not covering March, and 1-28 misses
		// leap day.
		{"0 0 1-29 2,3 *", "0 0 * 2,3 *"},
		{"0 0 1-28 2 *", "0 0 * 2 *"},
		// 1-29 in February ORs with Monday to cover every February
		// day; the star form is Mondays in February only.
		{"0 0 1-29 2 MON", "0 0 * 2 MON"},
		// OR mode never drops a month: the weekday rescues it.
		{"0 0 31 1,4 MON", "0 0 31 1 MON"},
		{"0 0 31 4 MON", "0 0 * 4 *"},
		// Leap day pinned to Sunday (AND) versus leap day or Sundays
		// in February (OR).
		{"0 0 29 2 */7", "0 0 29 2 0"},
		// Never-occurring versus occurring.
		{"0 0 31 4 *", "0 0 30 4 *"},
	}
	for _, pair := range distinct {
		a, err := wallcron.Canonical(pair[0], "UTC")
		if err != nil {
			t.Fatalf("Canonical(%q): %v", pair[0], err)
		}
		b, err := wallcron.Canonical(pair[1], "UTC")
		if err != nil {
			t.Fatalf("Canonical(%q): %v", pair[1], err)
		}
		if a == b {
			t.Errorf("Canonical(%q) == Canonical(%q) = %q, want distinct", pair[0], pair[1], a)
		}
	}

	// Fold mode outside UTC: a star minute or hour field fires at
	// both instants of an ambiguous wall time, the fixed spelling of
	// the same value set only at the first, so they are different
	// schedules even though their wall-clock predicates match. Only
	// UTC normalizes the fold mode away; a non-UTC zone keeps it
	// even when it currently observes no daylight saving
	// (Africa/Abidjan).
	foldDistinct := []struct {
		a, b     string
		timezone string
	}{
		{"0 * * * *", "0 0-23 * * *", "America/New_York"},
		{"*/1 0 * * *", "0-59 0 * * *", "America/New_York"},
		{"* * * * *", "0-59 0-23 1-31 1-12 0-6", "America/New_York"},
		{"*/15 1 * * *", "0,15,30,45 1 * * *", "America/New_York"},
		{"@hourly", "0 0-23 * * *", "America/New_York"},
		{"* * * * *", "0-59 0-23 * * *", "Africa/Abidjan"},
	}
	for _, tc := range foldDistinct {
		a, err := wallcron.Canonical(tc.a, tc.timezone)
		if err != nil {
			t.Fatalf("Canonical(%q, %q): %v", tc.a, tc.timezone, err)
		}
		b, err := wallcron.Canonical(tc.b, tc.timezone)
		if err != nil {
			t.Fatalf("Canonical(%q, %q): %v", tc.b, tc.timezone, err)
		}
		if a == b {
			t.Errorf("Canonical(%q, %q) == Canonical(%q, %q) = %q, want distinct", tc.a, tc.timezone, tc.b, tc.timezone, a)
		}
	}
}

func TestTimezoneCanonicalization(t *testing.T) {
	tests := map[string]string{
		"":              "UTC",
		"UTC":           "UTC",
		"Etc/UTC":       "UTC",
		"GMT":           "UTC",
		"Etc/GMT":       "UTC",
		"UCT":           "UTC",
		"Universal":     "UTC",
		"Zulu":          "UTC",
		"Etc/UCT":       "UTC",
		"Greenwich":     "UTC",
		"GMT+0":         "UTC",
		"US/Eastern":    "America/New_York",
		"Asia/Calcutta": "Asia/Kolkata",
		// Merged names canonicalize to the zone the catalog profile
		// links them to, including names a backzone-built host
		// tzdata.zi would keep as separate canonical zones (Accra,
		// Freetown, Reykjavik, Oslo) and the fixed-offset names
		// (CET, EST). Aliases of merged names resolve through to
		// the same canonical zone (Asmera, Timbuktu, Iceland).
		"Africa/Accra":       "Africa/Abidjan",
		"Africa/Freetown":    "Africa/Abidjan",
		"Africa/Timbuktu":    "Africa/Abidjan",
		"Atlantic/Reykjavik": "Africa/Abidjan",
		"Iceland":            "Africa/Abidjan",
		"Africa/Asmara":      "Africa/Nairobi",
		"Africa/Asmera":      "Africa/Nairobi",
		"Europe/Oslo":        "Europe/Berlin",
		"CET":                "Europe/Brussels",
		"EST":                "America/Panama",
		"America/New_York":   "America/New_York",
		// Letter case is ignored for manifest names, canonical and
		// alias alike, and the canonical spelling is stored.
		"utc":              "UTC",
		"Utc":              "UTC",
		"america/new_york": "America/New_York",
		"AMERICA/NEW_YORK": "America/New_York",
		"America/new_york": "America/New_York",
		"etc/utc":          "UTC",
		"ETC/UTC":          "UTC",
		"us/eastern":       "America/New_York",
		"US/EASTERN":       "America/New_York",
		"asia/kolkata":     "Asia/Kolkata",
		"asia/calcutta":    "Asia/Kolkata",
		"africa/accra":     "Africa/Abidjan",
		"AFRICA/ABIDJAN":   "Africa/Abidjan",
		// Canonical names that no alias points at resolve too:
		// the index covers the whole manifest, not just the
		// alias table.
		"africa/algiers":       "Africa/Algiers",
		"AFRICA/CASABLANCA":    "Africa/Casablanca",
		"europe/paris":         "Europe/Paris",
		"etc/gmt+5":            "Etc/GMT+5",
		"cst6cdt":              "CST6CDT",
		"gmt":                  "UTC",
		"greenwich":            "UTC",
		"  america/new_york  ": "America/New_York",
		"Africa/Abidjan":       "Africa/Abidjan",
		"  Asia/Kolkata  ":     "Asia/Kolkata",
	}
	for input, want := range tests {
		schedule, err := wallcron.Parse("0 0 * * *", input)
		if err != nil {
			t.Errorf("Parse timezone %q: %v", input, err)
			continue
		}
		if got := schedule.Timezone(); got != want {
			t.Errorf("Timezone(%q) = %q, want %q", input, got, want)
		}
	}
	for _, input := range []string{
		"Mars/Olympus", "mars/olympus", "america/new_yorkk", "not-a-zone",
		"etc/utc/extra", "america/", "Factory", "factory", "localtime",
		"posixrules", "Local", "LOCAL", "local",
	} {
		if _, err := wallcron.Parse("0 0 * * *", input); err == nil {
			t.Errorf("Parse timezone %q succeeded, want error", input)
		}
	}
	// Path spellings that time.LoadLocation would resolve through the
	// zoneinfo directory are not IANA names and must not be stored.
	for _, input := range []string{
		"./UTC", "Etc//UTC", "America/./New_York", "/UTC", "UTC/",
		"America//New_York", "../UTC", "America/../UTC", ".", "..",
		"America/.", "UTC/.", "./America/New_York", "America/New.York",
	} {
		if _, err := wallcron.Parse("0 0 * * *", input); err == nil {
			t.Errorf("Parse timezone %q succeeded, want error", input)
		}
	}
	// The zoneinfo "posix/" (duplicate tree) and "right/" (leap-second
	// variant) directory prefixes are not IANA names either, in any
	// letter case, even where the host zoneinfo tree provides them.
	for _, input := range []string{
		"posix/UTC", "posix/America/New_York", "posix/Etc/UTC",
		"right/UTC", "right/America/New_York", "right/Etc/UTC",
		"POSIX/UTC", "Posix/America/New_York", "RIGHT/UTC", "Right/UTC",
		"posix", "right", " posix/UTC ", " right/UTC ",
	} {
		if _, err := wallcron.Parse("0 0 * * *", input); err == nil {
			t.Errorf("Parse timezone %q succeeded, want error", input)
		}
		if _, err := wallcron.Canonical("0 0 * * *", input); err == nil {
			t.Errorf("Canonical timezone %q succeeded, want error", input)
		}
	}
}

func TestParseLengthBoundaries(t *testing.T) {
	// A normalized expression of exactly MaxExpressionLength is accepted;
	// one character more is rejected. Duplicate list values keep the
	// schedule valid at any length.
	expressionOfLength := func(length int) string {
		suffix := " * * * *"
		minute := ""
		for len(minute)+len(suffix) < length {
			minute += "0,"
		}
		minute = minute[:length-len(suffix)-1] + "0"
		return minute + suffix
	}
	if got := len(expressionOfLength(wallcron.MaxExpressionLength)); got != wallcron.MaxExpressionLength {
		t.Fatalf("fixture length = %d, want %d", got, wallcron.MaxExpressionLength)
	}
	if _, err := wallcron.Parse(expressionOfLength(wallcron.MaxExpressionLength), "UTC"); err != nil {
		t.Errorf("Parse(%d chars): %v, want success", wallcron.MaxExpressionLength, err)
	}
	if _, err := wallcron.Parse(expressionOfLength(wallcron.MaxExpressionLength+1), "UTC"); err == nil {
		t.Errorf("Parse(%d chars) succeeded, want error", wallcron.MaxExpressionLength+1)
	}

	// Whitespace padding does not count against either cap: only the
	// normalized expression and trimmed timezone are bounded.
	padded := " \t" + expressionOfLength(wallcron.MaxExpressionLength) + "   "
	if _, err := wallcron.Parse(padded, "   UTC   "); err != nil {
		t.Errorf("Parse(padded): %v, want success", err)
	}
	longTimezone := "UTC"
	for len(longTimezone) <= wallcron.MaxTimezoneLength {
		longTimezone += "x"
	}
	if _, err := wallcron.Parse("0 0 * * *", longTimezone); err == nil {
		t.Errorf("Parse(timezone %d chars) succeeded, want error", len(longTimezone))
	}
}
