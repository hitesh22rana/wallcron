package wallcron

import (
	"iter"
	"time"
)

// NextN returns the first n occurrences strictly after after, in
// ascending order in UTC. It is repeated Next: each occurrence is
// searched from the previous one (from after for the first), so the
// search horizon applies per step, not to the whole result, and the
// gap, fold and reserved zero instant rules are exactly Next's.
//
// Fewer than n occurrences are returned when a step finds no
// occurrence within the horizon after the previous one; the result
// then ends at the last occurrence found, with no zero time padding.
// n <= 0 returns an empty, non-nil slice. The initial capacity is
// bounded independently of n, so a huge n does not allocate eagerly;
// the slice grows only as occurrences are found, and eventually
// allocates in proportion to the occurrences returned, so callers
// must bound n themselves on a schedule that keeps occurring. Each
// step costs a Next search, so dense results cost that per
// occurrence.
func (s *Schedule) NextN(after time.Time, n int) []time.Time {
	s.mustValid()
	if n <= 0 {
		return []time.Time{}
	}
	occurrences := make([]time.Time, 0, min(n, 64))
	cursor := after
	for range n {
		next := s.Next(cursor)
		if next.IsZero() {
			break
		}
		occurrences = append(occurrences, next)
		cursor = next
	}
	return occurrences
}

// Between returns a lazy sequence of the occurrences in (start, end]:
// strictly after start and at or before end, in ascending order in
// UTC. It is empty when end is not after start. The gap, fold and
// reserved zero instant rules are exactly Next's, and each step is a
// Next search from the previous occurrence (from start for the
// first), so the horizon applies per step: iteration stops when the
// next occurrence is after end or none is found within the horizon,
// even if end lies further out.
//
// No search happens until the sequence is ranged over, each
// occurrence is computed on demand at the cost of one Next search,
// and breaking out of the range stops the search, so a wide window
// costs only the occurrences actually consumed, plus at most one
// lookahead search that finds the next occurrence past end or none
// within the horizon. Yielding the exact end needs no lookahead.
// The sequence can be ranged over again; each range starts fresh
// from start. A nil or zero receiver panics when
// Between is called, like every method except the unmarshal
// methods, not when iteration starts.
func (s *Schedule) Between(start, end time.Time) iter.Seq[time.Time] {
	s.mustValid()
	return func(yield func(time.Time) bool) {
		if !end.After(start) {
			return
		}
		cursor := start
		for {
			next := s.Next(cursor)
			if next.IsZero() || next.After(end) {
				return
			}
			if !yield(next) || next.Equal(end) {
				return
			}
			cursor = next
		}
	}
}
