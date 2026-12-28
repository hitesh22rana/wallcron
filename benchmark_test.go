package wallcron_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

// BenchmarkWorstCases covers schedules whose occurrence search walks the
// full horizon or a long gap: an hour that falls in a daylight-saving
// gap every year, a leap day pinned to a weekday across a non-leap
// century, a date that never exists, and dense schedules. Parse is
// benchmarked separately from the anchored search: Parse never checks
// occurrence, so its cost is grammar plus timezone resolution only.
// Report allocations with -benchmem.
func BenchmarkWorstCases(b *testing.B) {
	utc := time.UTC
	cases := []struct {
		name       string
		expression string
		timezone   string
		after      time.Time
		options    wallcron.Options
		// wantNoOccurrence marks the never-occurring cases, whose
		// anchored searches walk the full horizon.
		wantNoOccurrence bool
	}{
		{
			// The first Sunday of October is when Australia/Sydney
			// springs forward 02:00 to 03:00, so hour 2 never occurs
			// on a matching day and the search walks all 400 years.
			name:             "all-gap hour Sydney",
			expression:       "* 2 1-7 10 */7",
			timezone:         "Australia/Sydney",
			after:            time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			wantNoOccurrence: true,
		},
		{
			// The same all-gap hour shifted forward occurs on the
			// first Sunday of October instead of walking the horizon.
			name:       "all-gap hour Sydney shift-forward",
			expression: "* 2 1-7 10 */7",
			timezone:   "Australia/Sydney",
			after:      time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			options:    wallcron.Options{Gap: wallcron.GapShiftForward},
		},
		{
			name:       "hourly fold-second across fall-back",
			expression: "0 * * * *",
			timezone:   "America/New_York",
			after:      time.Date(2026, 11, 1, 4, 0, 0, 0, utc),
			options:    wallcron.Options{Fold: wallcron.FoldSecond},
		},
		{
			name:       "leap day Sunday across non-leap century",
			expression: "0 0 29 2 */7",
			timezone:   "UTC",
			after:      time.Date(2088, 2, 29, 0, 0, 0, 0, utc),
		},
		{
			name:             "never occurring April 31",
			expression:       "0 0 31 4 *",
			timezone:         "UTC",
			after:            time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			wantNoOccurrence: true,
		},
		{
			name:       "dense every minute",
			expression: "* * * * *",
			timezone:   "UTC",
			after:      time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
		},
		{
			name:       "dense every minute late in day",
			expression: "* * * * *",
			timezone:   "America/New_York",
			after:      time.Date(2026, 1, 1, 23, 59, 0, 0, utc),
		},
		{
			// Anchored inside the spring-forward transition, the
			// search scans a multi-segment date combination by
			// combination.
			name:       "dense every minute across spring-forward",
			expression: "* * * * *",
			timezone:   "America/New_York",
			after:      time.Date(2026, 3, 8, 6, 59, 0, 0, utc),
		},
		{
			name:       "hourly across fall-back fold",
			expression: "0 * * * *",
			timezone:   "America/New_York",
			after:      time.Date(2026, 11, 1, 4, 0, 0, 0, utc),
		},
		{
			name:       "Winnipeg midnight",
			expression: "0 0 * * *",
			timezone:   "America/Winnipeg",
			after:      time.Date(2026, 3, 8, 6, 0, 0, 0, utc),
		},
		{
			// Near the normalized length cap: a long duplicate
			// minute list is the worst parse input the grammar
			// accepts, whatever the value set collapses to.
			name:       "long minute list near length cap",
			expression: strings.Repeat("0,", 123) + "0 * * * *",
			timezone:   "UTC",
			after:      time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
		},
		{
			// Historical sub-minute offset (Europe/Paris before 1911).
			name:       "historical offset Paris 1890",
			expression: "0 0 * * *",
			timezone:   "Europe/Paris",
			after:      time.Date(1890, 1, 1, 0, 0, 0, 0, utc),
		},
	}
	for _, tc := range cases {
		b.Run("Parse/"+tc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, err := wallcron.ParseWithOptions(tc.expression, tc.timezone, tc.options); err != nil {
					b.Fatalf("Parse(%q, %q): %v", tc.expression, tc.timezone, err)
				}
			}
		})
		b.Run("Canonical/"+tc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, err := wallcron.CanonicalWithOptions(tc.expression, tc.timezone, tc.options); err != nil {
					b.Fatalf("Canonical(%q, %q): %v", tc.expression, tc.timezone, err)
				}
			}
		})
		b.Run("PrevBefore/"+tc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				// The all-gap Sydney case occurred historically, so
				// only the calendar-impossible case is guaranteed
				// no occurrence in reverse; either outcome is a
				// valid benchmark result here.
				_, _ = wallcron.PrevBeforeWithOptions(tc.expression, tc.timezone, tc.options, tc.after) //nolint:errcheck // either outcome is valid, see above
			}
		})
		b.Run("NextN/"+tc.name, func(b *testing.B) {
			schedule, err := wallcron.ParseWithOptions(tc.expression, tc.timezone, tc.options)
			if err != nil {
				b.Fatalf("Parse(%q, %q): %v", tc.expression, tc.timezone, err)
			}
			for i := 0; i < b.N; i++ {
				// An impossible schedule stops at the first step;
				// any other returns all ten.
				if got := schedule.NextN(tc.after, 10); (len(got) == 0) != tc.wantNoOccurrence {
					b.Fatalf("NextN(%q, %q) = %d occurrences, wantNoOccurrence %v", tc.expression, tc.timezone, len(got), tc.wantNoOccurrence)
				}
			}
		})
		b.Run("Between/"+tc.name, func(b *testing.B) {
			schedule, err := wallcron.ParseWithOptions(tc.expression, tc.timezone, tc.options)
			if err != nil {
				b.Fatalf("Parse(%q, %q): %v", tc.expression, tc.timezone, err)
			}
			end := tc.after.AddDate(500, 0, 0)
			for i := 0; i < b.N; i++ {
				count := 0
				for range schedule.Between(tc.after, end) {
					count++
					if count == 10 {
						break
					}
				}
				if (count == 0) != tc.wantNoOccurrence {
					b.Fatalf("Between(%q, %q) = %d occurrences, wantNoOccurrence %v", tc.expression, tc.timezone, count, tc.wantNoOccurrence)
				}
			}
		})
		b.Run("NextAfter/"+tc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				_, err := wallcron.NextAfterWithOptions(tc.expression, tc.timezone, tc.options, tc.after)
				if tc.wantNoOccurrence {
					if !errors.Is(err, wallcron.ErrNoOccurrence) {
						b.Fatalf("NextAfter(%q, %q) error = %v, want ErrNoOccurrence", tc.expression, tc.timezone, err)
					}
				} else if err != nil {
					b.Fatalf("NextAfter(%q, %q): %v", tc.expression, tc.timezone, err)
				}
			}
		})
	}
}

// BenchmarkIterationDense measures dense iteration throughput, not
// just the first few steps: NextN and Between are repeated Next, so
// 10,000 per-minute occurrences cost one search per occurrence.
// Report allocations with -benchmem.
func BenchmarkIterationDense(b *testing.B) {
	schedule, err := wallcron.Parse("* * * * *", "UTC")
	if err != nil {
		b.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const occurrences = 10000
	b.Run("NextN", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if got := schedule.NextN(start, occurrences); len(got) != occurrences {
				b.Fatalf("NextN = %d occurrences, want %d", len(got), occurrences)
			}
		}
	})
	b.Run("Between", func(b *testing.B) {
		end := start.Add(occurrences * time.Minute)
		for i := 0; i < b.N; i++ {
			count := 0
			for range schedule.Between(start, end) {
				count++
			}
			if count != occurrences {
				b.Fatalf("Between = %d occurrences, want %d", count, occurrences)
			}
		}
	})
}

// BenchmarkIterationDenseSeconds is BenchmarkIterationDense for an
// every-second schedule: the combination scan starts near the anchor
// instead of rescanning the date, so 10,000 occurrences stay one
// bounded search each, on a plain date, across a fold and a gap, and
// across a fully skipped day (whose dead sources must not pull the
// scan back over the whole date on every step).
func BenchmarkIterationDenseSeconds(b *testing.B) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	const occurrences = 10000
	for _, tc := range []struct {
		name       string
		expression string
		timezone   string
		after      time.Time
		options    wallcron.Options
	}{
		{"plain UTC", "* * * * * *", "UTC", start, wallcron.Options{Seconds: true}},
		{"fold America/New_York", "* * * * * *", "America/New_York", time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC), wallcron.Options{Seconds: true}},
		{"fold-first America/New_York", "* * * * * *", "America/New_York", time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC), wallcron.Options{Seconds: true, Fold: wallcron.FoldFirst}},
		{"gap America/New_York", "* * * * * *", "America/New_York", time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC), wallcron.Options{Seconds: true}},
		// The gap-shift source spans the skipped 02:00 hour, which
		// this schedule never fires in: it must stay dead instead of
		// pulling every step's scan back to 03:00 wall time.
		{"gap-shift hour after gap America/New_York", "* * 3 * * *", "America/New_York", time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC), wallcron.Options{Seconds: true, Gap: wallcron.GapShiftForward}},
		{"skipped day Pacific/Apia", "* * * * * *", "Pacific/Apia", time.Date(2011, 12, 30, 8, 0, 0, 0, time.UTC), wallcron.Options{Seconds: true}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			schedule, err := wallcron.ParseWithOptions(tc.expression, tc.timezone, tc.options)
			if err != nil {
				b.Fatal(err)
			}
			for i := 0; i < b.N; i++ {
				if got := schedule.NextN(tc.after, occurrences); len(got) != occurrences {
					b.Fatalf("NextN = %d occurrences, want %d", len(got), occurrences)
				}
			}
		})
	}
}

// BenchmarkTimezones measures the defensive copy: one allocation of
// the canonical name slice per call, so callers that list timezones
// often should keep the result. Report allocations with -benchmem.
func BenchmarkTimezones(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if zones := wallcron.Timezones(); len(zones) != 343 {
			b.Fatalf("Timezones() = %d names, want 343", len(zones))
		}
	}
}

// BenchmarkMatchesDense pins Matches cost for a dense schedule under
// a gap-shift policy, where candidate wall times are derived from the
// instant rather than enumerated. Report allocations with -benchmem.
func BenchmarkMatchesDense(b *testing.B) {
	for _, tc := range []struct {
		name    string
		options wallcron.Options
	}{
		{"gap-skip", wallcron.Options{}},
		{"gap-shift-forward", wallcron.Options{Gap: wallcron.GapShiftForward}},
		{"fold-second", wallcron.Options{Fold: wallcron.FoldSecond}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			schedule, err := wallcron.ParseWithOptions("* * * * *", "America/New_York", tc.options)
			if err != nil {
				b.Fatal(err)
			}
			instant := time.Date(2026, time.March, 8, 7, 30, 0, 0, time.UTC)
			for i := 0; i < b.N; i++ {
				if !schedule.Matches(instant) {
					b.Fatalf("Matches(%v) = false, want true", instant)
				}
			}
		})
	}
}
