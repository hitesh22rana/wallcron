package wallcron_test

import (
	"iter"
	"math"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

func assertOccurrences(t *testing.T, got, want []time.Time) {
	t.Helper()
	if !slices.EqualFunc(got, want, func(a, b time.Time) bool { return a.Equal(b) }) {
		t.Fatalf("occurrences = %v, want %v", got, want)
	}
	for i, occurrence := range got {
		if occurrence.Location() != time.UTC {
			t.Errorf("occurrence %d location = %v, want UTC", i, occurrence.Location())
		}
	}
}

func utcTimes(times ...time.Time) []time.Time { return times }

func TestNextN(t *testing.T) {
	utc := time.UTC
	for _, tc := range []struct {
		expression, timezone string
		after                time.Time
		n                    int
		want                 []time.Time
	}{
		// Exact anchor is excluded, like Next.
		{"0 0 * * *", "UTC", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), 3, utcTimes(
			time.Date(2026, 1, 2, 0, 0, 0, 0, utc),
			time.Date(2026, 1, 3, 0, 0, 0, 0, utc),
			time.Date(2026, 1, 4, 0, 0, 0, 0, utc),
		)},
		{"0 0 * * *", "UTC", time.Date(2026, 1, 1, 0, 0, 0, 0, utc), 1, utcTimes(
			time.Date(2026, 1, 2, 0, 0, 0, 0, utc),
		)},
		// Anchor a nanosecond before an occurrence includes it.
		{"0 0 * * *", "UTC", time.Date(2026, 1, 1, 0, 0, 0, 0, utc).Add(-time.Nanosecond), 2, utcTimes(
			time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			time.Date(2026, 1, 2, 0, 0, 0, 0, utc),
		)},
		// Fold: star hour fires at both instants, fixed fields once.
		{"0 * * * *", "America/New_York", time.Date(2026, 11, 1, 4, 0, 0, 0, utc), 4, utcTimes(
			time.Date(2026, 11, 1, 5, 0, 0, 0, utc),
			time.Date(2026, 11, 1, 6, 0, 0, 0, utc),
			time.Date(2026, 11, 1, 7, 0, 0, 0, utc),
			time.Date(2026, 11, 1, 8, 0, 0, 0, utc),
		)},
		{"30 1 * * *", "America/New_York", time.Date(2026, 11, 1, 4, 30, 0, 0, utc), 2, utcTimes(
			time.Date(2026, 11, 1, 5, 30, 0, 0, utc),
			time.Date(2026, 11, 2, 6, 30, 0, 0, utc),
		)},
		// Star minute crosses the fold with no skipped or doubled
		// instant.
		{"*/5 1 * * *", "America/New_York", time.Date(2026, 11, 1, 5, 50, 0, 0, utc), 4, utcTimes(
			time.Date(2026, 11, 1, 5, 55, 0, 0, utc),
			time.Date(2026, 11, 1, 6, 0, 0, 0, utc),
			time.Date(2026, 11, 1, 6, 5, 0, 0, utc),
			time.Date(2026, 11, 1, 6, 10, 0, 0, utc),
		)},
		// Gap day is skipped, not shifted.
		{"30 2 * * *", "America/New_York", time.Date(2026, 3, 7, 7, 30, 0, 0, utc), 2, utcTimes(
			time.Date(2026, 3, 9, 6, 30, 0, 0, utc),
			time.Date(2026, 3, 10, 6, 30, 0, 0, utc),
		)},
		// Midnight fold: consecutive instants across the repeated
		// evening, none skipped or doubled.
		{"* * * * *", "America/Goose_Bay", time.Date(1988, 10, 30, 1, 59, 0, 0, utc), 4, utcTimes(
			time.Date(1988, 10, 30, 2, 0, 0, 0, utc),
			time.Date(1988, 10, 30, 2, 1, 0, 0, utc),
			time.Date(1988, 10, 30, 2, 2, 0, 0, utc),
			time.Date(1988, 10, 30, 2, 3, 0, 0, utc),
		)},
		// Historical seconds offset, local alignment.
		{"0 0 * * *", "Europe/Paris", time.Date(1890, 1, 1, 0, 0, 0, 0, utc), 2, utcTimes(
			time.Date(1890, 1, 1, 23, 50, 39, 0, utc),
			time.Date(1890, 1, 2, 23, 50, 39, 0, utc),
		)},
		// Full-day skip: no occurrence on the skipped local date.
		{"0 0 * * *", "Pacific/Apia", time.Date(2011, 12, 29, 10, 0, 0, 0, utc), 2, utcTimes(
			time.Date(2011, 12, 30, 10, 0, 0, 0, utc),
			time.Date(2011, 12, 31, 10, 0, 0, 0, utc),
		)},
		// The reserved zero instant is skipped, never returned.
		{"* * * * *", "UTC", time.Time{}.Add(-2 * time.Minute), 3, utcTimes(
			time.Time{}.Add(-time.Minute),
			time.Time{}.Add(time.Minute),
			time.Time{}.Add(2*time.Minute),
		)},
		{"* * * * *", "UTC", time.Time{}, 2, utcTimes(
			time.Time{}.Add(time.Minute),
			time.Time{}.Add(2*time.Minute),
		)},
		// Long gaps chain: each step searches from the previous
		// occurrence, across the non-leap century.
		{"0 0 29 2 */7", "UTC", time.Date(2088, 2, 29, 0, 0, 0, 0, utc), 3, utcTimes(
			time.Date(2128, 2, 29, 0, 0, 0, 0, utc),
			time.Date(2156, 2, 29, 0, 0, 0, 0, utc),
			time.Date(2184, 2, 29, 0, 0, 0, 0, utc),
		)},
	} {
		schedule := mustParse(t, tc.expression, tc.timezone)
		assertOccurrences(t, schedule.NextN(tc.after, tc.n), tc.want)
	}
}

func TestNextNNonPositiveAndHuge(t *testing.T) {
	schedule := mustParse(t, "0 0 * * *", "UTC")
	after := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, n := range []int{0, -1, math.MinInt} {
		got := schedule.NextN(after, n)
		if got == nil || len(got) != 0 {
			t.Errorf("NextN(after, %d) = %v, want empty non-nil slice", n, got)
		}
	}
	// A huge n must not allocate eagerly: an impossible schedule
	// returns at once, with capacity bounded independently of n.
	impossible := mustParse(t, "0 0 30 2 *", "UTC")
	got := impossible.NextN(after, math.MaxInt)
	if got == nil || len(got) != 0 {
		t.Errorf("NextN impossible with MaxInt = %v, want empty non-nil slice", got)
	}
	if got := impossible.NextN(after, 1_000_000); cap(got) > 64 {
		t.Errorf("NextN impossible cap = %d, want at most 64 (no eager allocation of n)", cap(got))
	}
}

// TestNextNFewerThanN pins stopping at the horizon: the Sydney
// all-gap schedule last occurred in 2007, so asking for more than
// remain returns just those, with no zero padding, however large n is.
func TestNextNFewerThanN(t *testing.T) {
	schedule := mustParse(t, "* 2 1-7 10 */7", "Australia/Sydney")
	after := time.Date(2007, 10, 6, 16, 57, 0, 0, time.UTC)
	want := utcTimes(
		time.Date(2007, 10, 6, 16, 58, 0, 0, time.UTC),
		time.Date(2007, 10, 6, 16, 59, 0, 0, time.UTC),
	)
	assertOccurrences(t, schedule.NextN(after, 5), want)
	assertOccurrences(t, schedule.NextN(after, math.MaxInt), want)
	// None at all after the last occurrence.
	assertOccurrences(t, schedule.NextN(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 5), nil)
}

// TestNextNSpansBeyondOneHorizon pins the horizon as per step: 401
// yearly occurrences span more than the 400-year horizon from the
// anchor, which a single-window implementation would truncate.
func TestNextNSpansBeyondOneHorizon(t *testing.T) {
	schedule := mustParse(t, "0 0 1 1 *", "UTC")
	got := schedule.NextN(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 401)
	if len(got) != 401 {
		t.Fatalf("NextN yearly 401 = %d occurrences, want 401", len(got))
	}
	if want := time.Date(2427, 1, 1, 0, 0, 0, 0, time.UTC); !got[400].Equal(want) {
		t.Errorf("last yearly occurrence = %s, want %s", got[400], want)
	}
	for i := 1; i < len(got); i++ {
		if !got[i].After(got[i-1]) {
			t.Fatalf("occurrences not strictly increasing at %d: %s then %s", i, got[i-1], got[i])
		}
	}
}

func TestBetweenBoundaries(t *testing.T) {
	utc := time.UTC
	jan := func(day, hour int) time.Time { return time.Date(2026, 1, day, hour, 0, 0, 0, utc) }
	daily := mustParse(t, "0 0 * * *", "UTC")
	for _, tc := range []struct {
		name       string
		start, end time.Time
		want       []time.Time
	}{
		// (start, end]: start exact excluded, end exact included.
		{"exact both", jan(1, 0), jan(3, 0), utcTimes(jan(2, 0), jan(3, 0))},
		{"end a nanosecond early", jan(1, 0), jan(3, 0).Add(-time.Nanosecond), utcTimes(jan(2, 0))},
		{"start a nanosecond early", jan(1, 0).Add(-time.Nanosecond), jan(2, 0), utcTimes(jan(1, 0), jan(2, 0))},
		{"single at end", jan(1, 12), jan(2, 0), utcTimes(jan(2, 0))},
		{"none inside", jan(1, 1), jan(1, 23), nil},
		{"end equals start", jan(1, 0), jan(1, 0), nil},
		{"end before start", jan(3, 0), jan(1, 0), nil},
		{"end a nanosecond before start", jan(1, 0), jan(1, 0).Add(-time.Nanosecond), nil},
	} {
		assertOccurrences(t, slices.Collect(daily.Between(tc.start, tc.end)), tc.want)
	}
	// Bounds are instants, whatever location they carry: 05:30 IST
	// is exactly midnight UTC.
	ist := time.FixedZone("IST", 5*3600+1800)
	start := time.Date(2026, 1, 1, 5, 30, 0, 0, ist)
	end := time.Date(2026, 1, 3, 5, 30, 0, 0, ist)
	assertOccurrences(t, slices.Collect(daily.Between(start, end)), utcTimes(jan(2, 0), jan(3, 0)))
}

func TestBetweenFoldGapAndZero(t *testing.T) {
	utc := time.UTC
	for _, tc := range []struct {
		expression, timezone string
		start, end           time.Time
		want                 []time.Time
	}{
		// Star hour: both fold instants, end exact included.
		{
			"0 * * * *", "America/New_York",
			time.Date(2026, 11, 1, 4, 0, 0, 0, utc), time.Date(2026, 11, 1, 7, 0, 0, 0, utc),
			utcTimes(
				time.Date(2026, 11, 1, 5, 0, 0, 0, utc),
				time.Date(2026, 11, 1, 6, 0, 0, 0, utc),
				time.Date(2026, 11, 1, 7, 0, 0, 0, utc),
			),
		},
		// Fixed fields: the second fold instant is not an occurrence
		// even when it is exactly end.
		{
			"30 1 * * *", "America/New_York",
			time.Date(2026, 11, 1, 4, 0, 0, 0, utc), time.Date(2026, 11, 1, 6, 30, 0, 0, utc),
			utcTimes(time.Date(2026, 11, 1, 5, 30, 0, 0, utc)),
		},
		// Gap day contributes nothing.
		{
			"30 2 * * *", "America/New_York",
			time.Date(2026, 3, 7, 7, 30, 0, 0, utc), time.Date(2026, 3, 9, 6, 30, 0, 0, utc),
			utcTimes(time.Date(2026, 3, 9, 6, 30, 0, 0, utc)),
		},
		// Midnight fold, consecutive instants.
		{
			"* * * * *", "America/Goose_Bay",
			time.Date(1988, 10, 30, 1, 59, 0, 0, utc), time.Date(1988, 10, 30, 2, 2, 0, 0, utc),
			utcTimes(
				time.Date(1988, 10, 30, 2, 0, 0, 0, utc),
				time.Date(1988, 10, 30, 2, 1, 0, 0, utc),
				time.Date(1988, 10, 30, 2, 2, 0, 0, utc),
			),
		},
		// Historical seconds offset at both bounds.
		{
			"0 0 * * *", "Europe/Paris",
			time.Date(1890, 1, 1, 23, 50, 39, 0, utc), time.Date(1890, 1, 2, 23, 50, 39, 0, utc),
			utcTimes(time.Date(1890, 1, 2, 23, 50, 39, 0, utc)),
		},
		// The reserved zero instant is never yielded, even as end.
		{
			"* * * * *", "UTC",
			time.Time{}.Add(-2 * time.Minute), time.Time{}.Add(time.Minute),
			utcTimes(time.Time{}.Add(-time.Minute), time.Time{}.Add(time.Minute)),
		},
		{
			"* * * * *", "UTC",
			time.Time{}.Add(-2 * time.Minute),
			time.Time{},
			utcTimes(time.Time{}.Add(-time.Minute)),
		},
		{
			"* * * * *", "UTC",
			time.Time{},
			time.Time{}.Add(2 * time.Minute),
			utcTimes(time.Time{}.Add(time.Minute), time.Time{}.Add(2*time.Minute)),
		},
	} {
		schedule := mustParse(t, tc.expression, tc.timezone)
		assertOccurrences(t, slices.Collect(schedule.Between(tc.start, tc.end)), tc.want)
	}
}

// TestBetweenHorizon pins the per-step horizon in both directions of
// the claim: a window spanning more than one horizon still yields
// every yearly occurrence up to an exact end, and a window whose
// next occurrence lies beyond the horizon ends there even though
// end is far later.
func TestBetweenHorizon(t *testing.T) {
	yearly := mustParse(t, "0 0 1 1 *", "UTC")
	got := slices.Collect(yearly.Between(
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2427, 1, 1, 0, 0, 0, 0, time.UTC),
	))
	if len(got) != 401 {
		t.Fatalf("Between yearly across horizon = %d occurrences, want 401", len(got))
	}
	if want := time.Date(2427, 1, 1, 0, 0, 0, 0, time.UTC); !got[400].Equal(want) {
		t.Errorf("Between yearly last = %s, want %s (end exact, included)", got[400], want)
	}
	sydney := mustParse(t, "* 2 1-7 10 */7", "Australia/Sydney")
	assertOccurrences(t, slices.Collect(sydney.Between(
		time.Date(2007, 10, 6, 16, 57, 0, 0, time.UTC),
		time.Date(3000, 1, 1, 0, 0, 0, 0, time.UTC),
	)), utcTimes(
		time.Date(2007, 10, 6, 16, 58, 0, 0, time.UTC),
		time.Date(2007, 10, 6, 16, 59, 0, 0, time.UTC),
	))
	impossible := mustParse(t, "0 0 30 2 *", "UTC")
	assertOccurrences(t, slices.Collect(impossible.Between(
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(3000, 1, 1, 0, 0, 0, 0, time.UTC),
	)), nil)
}

// TestBetweenLazyAndEarlyBreak pins laziness: taking three
// occurrences from an every-minute window to the year 9999 returns
// at once, which an eager collection of the window cannot do.
func TestBetweenLazyAndEarlyBreak(t *testing.T) {
	schedule := mustParse(t, "* * * * *", "UTC")
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var got []time.Time
	for occurrence := range schedule.Between(start, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)) {
		got = append(got, occurrence)
		if len(got) == 3 {
			break
		}
	}
	assertOccurrences(t, got, utcTimes(
		start.Add(time.Minute), start.Add(2*time.Minute), start.Add(3*time.Minute),
	))
}

// TestBetweenSearchesOnlyWhatIsConsumed pins the laziness contract
// by allocation count, not timing: a horizon search allocates
// hundreds of times, a cheap step a handful, so each scenario below
// stays far under the bound only if no extra search happens.
// Construction searches nothing, breaking after one yield searches
// once, yielding the exact end needs no lookahead horizon search,
// and a reversed window returns without searching at all.
func TestBetweenSearchesOnlyWhatIsConsumed(t *testing.T) {
	sydney := mustParse(t, "* 2 1-7 10 */7", "Australia/Sydney")
	last := time.Date(2007, 10, 6, 16, 59, 0, 0, time.UTC)
	far := time.Date(3000, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		run  func()
	}{
		{"construction", func() { _ = sydney.Between(last, far) }},
		{"early break", func() {
			for range sydney.Between(last.Add(-time.Minute), far) {
				break
			}
		}},
		{"exact end fully consumed", func() {
			// End in the schedule location, not UTC: the
			// no-lookahead stop compares instants, not structs.
			_ = slices.Collect(sydney.Between(last.Add(-time.Minute), last.In(sydney.Location())))
		}},
		{"reversed window", func() {
			_ = slices.Collect(sydney.Between(far, last))
		}},
	} {
		if allocs := testing.AllocsPerRun(10, tc.run); allocs > 50 {
			t.Errorf("%s allocated %.0f times per run, want at most 50 (an extra horizon search allocates hundreds)", tc.name, allocs)
		}
	}
}

// TestBetweenRerangeAndInterleave pins per-range state: a sequence
// ranged partially, then in full, then interleaved with another
// range of itself, yields the same occurrences each time.
func TestBetweenRerangeAndInterleave(t *testing.T) {
	schedule := mustParse(t, "0 * * * *", "America/New_York")
	start := time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC)
	end := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	seq := schedule.Between(start, end)
	want := utcTimes(
		time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 1, 7, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC),
	)
	for occurrence := range seq {
		assertOccurrences(t, []time.Time{occurrence}, want[:1])
		break
	}
	assertOccurrences(t, slices.Collect(seq), want)
	assertOccurrences(t, slices.Collect(seq), want)

	next, stop := iter.Pull(seq)
	defer stop()
	first, ok := next()
	if !ok {
		t.Fatal("Pull first = not ok, want first occurrence")
	}
	assertOccurrences(t, slices.Collect(seq), want)
	rest := []time.Time{first}
	for {
		occurrence, ok := next()
		if !ok {
			break
		}
		rest = append(rest, occurrence)
	}
	assertOccurrences(t, rest, want)
	// Pulling past the end keeps reporting exhaustion.
	if _, ok := next(); ok {
		t.Errorf("Pull past end = ok, want exhausted")
	}
}

// TestIterationConsistency sweeps a fold weekend: Between and NextN
// agree with repeated Next, every result Matches, and the sequence
// is strictly increasing inside its bounds.
func TestIterationConsistency(t *testing.T) {
	for _, expression := range []string{"*/17 3-20 * * *", "30 1 * * *", "0 * * * *"} {
		schedule := mustParse(t, expression, "America/New_York")
		start := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
		end := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
		between := slices.Collect(schedule.Between(start, end))
		assertOccurrences(t, schedule.NextN(start, len(between)), between)
		if len(between) == 0 {
			t.Fatalf("%q Between over fold weekend is empty", expression)
		}
		for i, occurrence := range between {
			if !occurrence.After(start) || occurrence.After(end) {
				t.Errorf("%q occurrence %s outside (start, end]", expression, occurrence)
			}
			if !schedule.Matches(occurrence) {
				t.Errorf("%q occurrence %s does not Match", expression, occurrence)
			}
			if i > 0 && !occurrence.After(between[i-1]) {
				t.Errorf("%q occurrences not strictly increasing at %s", expression, occurrence)
			}
		}
		// One more than fits: the next occurrence is past end.
		if extra := schedule.NextN(start, len(between)+1); len(extra) != len(between)+1 || !extra[len(between)].After(end) {
			t.Errorf("%q NextN one past window = %v, want last past end", expression, extra)
		}
	}
}

// TestIterationConcurrentUse exercises one sequence and NextN from
// many goroutines; the race detector decides.
func TestIterationConcurrentUse(t *testing.T) {
	schedule := mustParse(t, "*/5 * * * *", "America/New_York")
	start := time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC)
	end := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	seq := schedule.Between(start, end)
	want := slices.Collect(seq)
	var group sync.WaitGroup
	for range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			if got := slices.Collect(seq); !slices.EqualFunc(got, want, func(a, b time.Time) bool { return a.Equal(b) }) {
				t.Errorf("concurrent Between = %v, want %v", got, want)
			}
			if got := schedule.NextN(start, len(want)); !slices.EqualFunc(got, want, func(a, b time.Time) bool { return a.Equal(b) }) {
				t.Errorf("concurrent NextN = %v, want %v", got, want)
			}
		}()
	}
	group.Wait()
}

// TestIterationNilZeroPanics pins guard order: an invalid receiver
// panics even when the arguments alone would make the result empty,
// and Between panics at call time, before any iteration.
func TestIterationNilZeroPanics(t *testing.T) {
	after := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var nilSchedule *wallcron.Schedule
	for _, schedule := range []*wallcron.Schedule{nilSchedule, {}} {
		for name, call := range map[string]func(){
			"NextN positive":   func() { _ = schedule.NextN(after, 3) },
			"NextN zero":       func() { _ = schedule.NextN(after, 0) },
			"NextN negative":   func() { _ = schedule.NextN(after, -1) },
			"Between":          func() { _ = schedule.Between(after, after.Add(time.Hour)) },
			"Between empty":    func() { _ = schedule.Between(after, after) },
			"Between reversed": func() { _ = schedule.Between(after.Add(time.Hour), after) },
		} {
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
