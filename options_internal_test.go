package wallcron

import (
	"testing"
	"time"
)

// Synthetic offset segments pin candidate selection beyond what any
// real zone produces: a wall time occurring six times, and a gap
// boundary preceded by a fold boundary.
func TestEachWallCandidateSyntheticSegments(t *testing.T) {
	wall := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	// Segment i has offset -i hours, so the wall time occurs at
	// wall+i hours; each segment starts half an hour before its own
	// candidate, keeping every candidate inside its segment.
	segments := make([]offsetSegment, 6)
	for i := range segments {
		segments[i] = offsetSegment{
			start:  wall.Add(time.Duration(i)*time.Hour - 30*time.Minute),
			offset: -i * 3600,
		}
	}
	collect := func(options Options) []time.Time {
		schedule, err := ParseWithOptions("0 12 * * *", "UTC", options)
		if err != nil {
			t.Fatal(err)
		}
		var got []time.Time
		schedule.eachWallCandidate(wall, segments, func(candidate time.Time) {
			got = append(got, candidate)
		})
		return got
	}
	if got := collect(Options{Fold: FoldBoth}); len(got) != 6 || !got[5].Equal(wall.Add(5*time.Hour)) {
		t.Errorf("FoldBoth over six candidates = %v, want six ending %v", got, wall.Add(5*time.Hour))
	}
	if got := collect(Options{Fold: FoldSecond}); len(got) != 1 || !got[0].Equal(wall.Add(time.Hour)) {
		t.Errorf("FoldSecond over six candidates = %v, want [%v]", got, wall.Add(time.Hour))
	}
	if got := collect(Options{Fold: FoldFirst}); len(got) != 1 || !got[0].Equal(wall) {
		t.Errorf("FoldFirst over six candidates = %v, want [%v]", got, wall)
	}
}

func TestGapCandidateSyntheticSegments(t *testing.T) {
	transition := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	segments := []offsetSegment{
		{start: transition.Add(-48 * time.Hour), offset: 0},
		// A fold boundary first: offset decreases, no gap.
		{start: transition.Add(-24 * time.Hour), offset: -3600},
		// Then a gap boundary: offset jumps -1h to +1h at the
		// transition, skipping wall times [11:00, 13:00).
		{start: transition, offset: 3600},
	}
	forward, err := ParseWithOptions("0 12 * * *", "UTC", Options{Gap: GapShiftForward})
	if err != nil {
		t.Fatal(err)
	}
	wall := transition // 12:00 wall, inside the gap.
	candidate, ok := forward.gapCandidate(wall, segments)
	if !ok || !candidate.Equal(transition.Add(time.Hour)) {
		t.Errorf("gapCandidate forward = %v, %v; want %v, true", candidate, ok, transition.Add(time.Hour))
	}
	backward, err := ParseWithOptions("0 12 * * *", "UTC", Options{Gap: GapShiftBackward})
	if err != nil {
		t.Fatal(err)
	}
	candidate, ok = backward.gapCandidate(wall, segments)
	if !ok || !candidate.Equal(transition.Add(-time.Hour)) {
		t.Errorf("gapCandidate backward = %v, %v; want %v, true", candidate, ok, transition.Add(-time.Hour))
	}
	// GapSkip never shifts, even inside a gap.
	skip, err := ParseWithOptions("0 12 * * *", "UTC", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := skip.gapCandidate(wall, segments); ok {
		t.Error("gapCandidate under GapSkip returned a candidate")
	}
	// A wall time outside every gap has no shifted candidate.
	if _, ok := forward.gapCandidate(transition.Add(5*time.Hour), segments); ok {
		t.Error("gapCandidate outside gap returned a candidate")
	}
}

// Out-of-range policies are rejected at construction; the internal
// fallbacks treat them as the defaults rather than panicking.
func TestInvalidPolicyInternalFallbacks(t *testing.T) {
	_, fields, err := parseExpression("30 1 * * *", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := (Options{Fold: FoldPolicy(9)}).selection(fields); got != foldFirstOnly {
		t.Errorf("invalid fold selection = %v, want foldFirstOnly", got)
	}
	_, starFields, err := parseExpression("*/30 1 * * *", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := (Options{Fold: FoldPolicy(9)}).selection(starFields); got != foldEvery {
		t.Errorf("invalid fold selection on star fields = %v, want foldEvery", got)
	}
	if got := gapMode("America/New_York", Options{Gap: GapPolicy(9)}); got != "" {
		t.Errorf("invalid gap mode = %q, want empty", got)
	}
}

// The horizon endpoint is inclusive with policies too: the scheduled
// wall date one horizon out is examined, one day less is not enough.
func TestOptionsHorizonEndpoint(t *testing.T) {
	schedule, err := ParseWithOptions("0 * 8 1 *", "UTC", Options{Fold: FoldSecond, Gap: GapShiftForward})
	if err != nil {
		t.Fatal(err)
	}
	anchor := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	want := time.Date(2026, time.January, 8, 0, 0, 0, 0, time.UTC)
	if got := schedule.nextWithin(anchor, 7); !got.Equal(want) {
		t.Errorf("nextWithin horizon 7 = %v, want %v", got, want)
	}
	if got := schedule.nextWithin(anchor, 6); !got.IsZero() {
		t.Errorf("nextWithin horizon 6 = %v, want zero", got)
	}
}

// A source whose wall interval holds no combination is dead and must
// not pull the scan bound back: the New York spring gap source spans
// 02:00 to 03:00 wall time, which an hour-3 seconds schedule never
// fires in, so dense Next after the gap starts at the anchor instead
// of rescanning the hour on every step. Prev mirrors it.
func TestWallBoundIgnoresCombinationFreeSources(t *testing.T) {
	dayStart := time.Date(2026, time.March, 8, 0, 0, 0, 0, time.UTC)
	next, err := ParseWithOptions("* * 3 * * *", "America/New_York",
		Options{Seconds: true, Gap: GapShiftForward})
	if err != nil {
		t.Fatal(err)
	}
	sources := next.wallSources(dayOffsetSegments(dayStart, next.location), dayStart)
	after := time.Date(2026, time.March, 8, 7, 0, 0, 0, time.UTC)
	if got, want := next.nextWallBound(sources, dayStart, after),
		time.Date(2026, time.March, 8, 3, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("nextWallBound = %v, want %v (03:00 wall, one second before the next combination)", got, want)
	}
	prev, err := ParseWithOptions("* * 1 * * *", "America/New_York",
		Options{Seconds: true, Gap: GapShiftBackward})
	if err != nil {
		t.Fatal(err)
	}
	sources = prev.wallSources(dayOffsetSegments(dayStart, prev.location), dayStart)
	before := time.Date(2026, time.March, 8, 7, 30, 0, 0, time.UTC)
	if got, want := prev.prevWallBound(sources, dayStart, before),
		time.Date(2026, time.March, 8, 2, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("prevWallBound = %v, want %v (02:00 wall, one second after the last combination)", got, want)
	}
}
