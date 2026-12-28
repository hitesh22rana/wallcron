package wallcron

import "time"

// Next returns the first occurrence strictly after after, in UTC, or the
// zero time when the schedule has no occurrence within the search
// horizon (NextAfter reports that case as an error wrapping
// ErrNoOccurrence). The zero instant itself is reserved as that absence
// sentinel and never returned as an occurrence: the search skips it and
// continues to the next occurrence. Occurrences before it are supported.
//
// The search walks wall-clock dates in the schedule's timezone, starting
// at the reference time's local date: one date earlier for a schedule
// whose occurrences can belong to the previous wall date (a both-folds
// or second-fold schedule, whose later fold occurrence can belong to the
// previous wall date when the ambiguous interval crosses midnight
// (America/Goose_Bay fell back 00:01 to 23:01 in 2010, so an
// every-minute schedule anchored at 00:00 first-fold next fires at
// 23:01 second-fold on the previous date), and for a gap-shifted
// schedule, whose shifted occurrence can land on the anchor's date
// from the previous wall date (a fully skipped day shifted forward);
// within each matching date it walks the sorted hour/minute
// combinations. Wall times in a daylight-saving gap follow the gap
// policy: skipped by default, or shifted forward or backward by the
// length of the gap. Ambiguous wall times during fall-back follow the
// fold policy: by default both instants when the minute or hour field
// carries the star bit, keeping an every-minute or hourly cadence
// through the repeated hour, and their earlier instant only when both
// fields are fixed, so a fixed-time schedule runs once even when the
// reference time sits inside the repeated hour; FoldFirst, FoldSecond
// and FoldBoth override that rule.
// The earliest firing instant strictly after after wins; candidate
// instants are compared as instants, not in wall order, because wall
// order interleaves the folds: examining 01:00 before 01:59 in wall
// order encounters the second fold of 01:00 (06:00Z in New York)
// before the earlier first fold of 01:59 (05:59Z). Across wall dates
// too: at Goose Bay the next date's 00:00
// first-fold (03:00Z) precedes the previous date's 23:01 second-fold
// (03:01Z), so returning the first date with a candidate would skip
// it. The search therefore keeps the earliest candidate seen and
// continues until a wall date whose earliest possible instant cannot
// beat it: IANA offsets lie within a day of UTC, so no candidate on a
// date starting (as UTC) at least a day after the best candidate can
// precede it. Walking wall dates instead of instants keeps sub-hour and
// multi-hour shifts (Lord Howe, Chatham, Troll), midnight transitions
// (Beirut, Cairo) and full-day skips (Pacific/Apia in 2011) correct,
// where instant-stepping searches return past, non-matching or
// wrong-fold occurrences or never terminate.
//
// The timezone's UTC-offset segments are resolved once per matching
// date (see dayOffsetSegments) and every hour/minute combination that
// date is then evaluated arithmetically against them. Probing the zone
// per combination instead made a schedule whose matching hour falls in
// a daylight-saving gap every year (for example "* 2 1-7 10 */7" in
// Australia/Sydney, whose first Sunday of October springs forward
// 02:00 to 03:00) walk the full horizon at sixty evaluated wall times per
// matching date, each evaluation re-deriving the zone rules for a
// far-future year.
func (s *Schedule) Next(after time.Time) time.Time {
	return s.nextWithin(after, horizonDays)
}

// nextWithin is Next with an explicit horizon in wall-date offsets, so
// tests can pin the inclusive endpoint without a 400-year fixture.
func (s *Schedule) nextWithin(after time.Time, horizon int) time.Time {
	s.mustValid()
	reference := after.In(s.location)
	year, month, day := reference.Date()
	weekday := int(reference.Weekday())
	offset := 0
	if firesBothFolds(s.fields) || s.options != (Options{}) {
		// A later-fold or gap-shifted occurrence on the previous
		// wall date can still lie ahead when the ambiguous interval
		// crosses midnight or a skipped day shifts forward; examine
		// that date too. The offset starts at -1 so the horizon
		// still ends one Gregorian cycle after the reference date.
		previous := time.Date(year, month, day-1, 0, 0, 0, 0, time.UTC)
		year, month, day = previous.Date()
		weekday = (weekday + 6) % 7
		offset = -1
	}
	// The walk is integer calendar arithmetic over wall dates, skipping
	// unselected months whole, so even a full-horizon search (a schedule
	// that never occurs) is a bounded loop over selected-month days. The
	// inclusive bound examines the reference date plus the same calendar
	// date one Gregorian cycle later.
	months := s.fields[monthField]
	var best time.Time
	for offset <= horizon {
		if !best.IsZero() && !time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Add(-24*time.Hour).Before(best) {
			// Every candidate on this and later wall dates is at
			// or after best (see the bound above), so best is the
			// earliest occurrence. Adjacent dates that overlap
			// best in instant order have already been compared.
			return best
		}
		lastDay := daysInMonth(year, int(month))
		step := 1
		if !months.contains(int(month)) {
			step = lastDay - day + 1
		} else if s.matchesDay(day, weekday) {
			if instant := s.nextOnDay(year, month, day, after); earlierOccurrence(instant, best) {
				best = instant
			}
		}
		offset += step
		weekday = (weekday + step) % 7
		day += step
		if day > lastDay {
			day = 1
			month++
			if month > time.December {
				month = time.January
				year++
			}
		}
	}
	// The horizon ended: best is the earliest candidate within it, or
	// the zero time when none was found.
	return best
}

// Prev returns the last occurrence strictly before before, in UTC, or
// the zero time when the schedule has no occurrence within the search
// horizon (PrevBefore reports that case as an error wrapping
// ErrNoOccurrence). The zero instant itself is reserved as that absence
// sentinel and never returned as an occurrence: the search skips it and
// continues to the previous occurrence. Occurrences before it are
// supported.
//
// The search mirrors Next in reverse: it walks wall-clock dates in
// the schedule's timezone, starting one date later than the reference
// time's local date, because a first-fold occurrence can belong to
// that later date when the ambiguous interval crosses midnight
// (America/Goose_Bay fell back 00:01 to 22:01 in 1988, so an
// every-minute schedule anchored at the transition instant, local
// 22:01 second-fold on the previous date, last fired at 00:00
// first-fold on the next date; a gap-shifted occurrence can likewise
// belong to that later wall date, shifted backward into the anchor's
// date). Gap and fold rules are exactly Next's, policies included.
// The latest firing instant strictly before before wins; candidate
// instants are compared as instants, not in wall order, because wall
// order interleaves the folds. The search keeps the latest candidate
// seen and continues until a wall date whose latest possible instant
// cannot beat it: IANA offsets lie within a day of UTC, so no candidate
// on a date starting (as UTC) at least two days before the best
// candidate can follow it.
func (s *Schedule) Prev(before time.Time) time.Time {
	return s.prevWithin(before, horizonDays)
}

// prevWithin is Prev with an explicit horizon in wall-date offsets, so
// tests can pin the inclusive endpoint without a 400-year fixture.
func (s *Schedule) prevWithin(before time.Time, horizon int) time.Time {
	s.mustValid()
	reference := before.In(s.location)
	year, month, day := reference.Date()
	weekday := int(reference.Weekday())
	// Always examine one later wall date first: a first-fold
	// occurrence can belong to it while the anchor sits in the second
	// fold of the previous evening, for fixed schedules too, unlike
	// Next where the earlier date is examined only for both-folds and
	// non-default-policy schedules.
	next := time.Date(year, month, day+1, 0, 0, 0, 0, time.UTC)
	year, month, day = next.Date()
	weekday = (weekday + 1) % 7
	offset := 1
	months := s.fields[monthField]
	var best time.Time
	for offset >= -horizon {
		if !best.IsZero() && prevDateExhausted(time.Date(year, month, day, 0, 0, 0, 0, time.UTC), best) {
			return best
		}
		step := 1
		if !months.contains(int(month)) {
			step = day
		} else if s.matchesDay(day, weekday) {
			if instant := s.prevOnDay(year, month, day, before); laterOccurrence(instant, best) {
				best = instant
			}
		}
		offset -= step
		weekday = (weekday + 7 - step%7) % 7
		day -= step
		if day < 1 {
			month--
			if month < time.January {
				month = time.December
				year--
			}
			day = daysInMonth(year, int(month))
		}
	}
	return best
}

// prevDateExhausted reports whether no candidate on the wall date
// starting at dayStart (a UTC container) or any earlier date can beat
// best. A wall time w on that date at UTC offset o is the instant
// dayStart+w-o, with w under 24h and IANA offsets within a day of UTC,
// so every such candidate is before dayStart+48h. The bound is the
// one the within-a-day offset invariant proves; tighter bounds happen
// to agree on current catalog data (the most negative offset is
// Asia/Manila's historical -15:56, and no fold at a comparably
// negative offset lets an earlier date beat a later one past 36h),
// but they would rest on those accidents of the data, not the
// invariant, so the search keeps 48h.
func prevDateExhausted(dayStart, best time.Time) bool {
	return !dayStart.Add(48 * time.Hour).After(best)
}

// prevOnDay returns the latest occurrence on one matching wall-clock
// date strictly before before, in UTC, applying the same segment and
// fold rules as nextOnDay. On a single-segment date candidates ascend
// with wall time, so scanning combinations in reverse finds the latest
// first, and a date lying wholly at or after before needs no scan.
func (s *Schedule) prevOnDay(year int, month time.Month, day int, before time.Time) time.Time {
	dayStart := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	segments := dayOffsetSegments(dayStart, s.location)
	if len(segments) == 1 {
		return s.prevSingleSegment(dayStart, segments, before)
	}
	var best time.Time
	fast := s.defaultShaped()
	firstOnly := s.selection == foldFirstOnly
	hours := s.fields[hourField].values
	minutes := s.fields[minuteField].values
	for hi := len(hours) - 1; hi >= 0; hi-- {
		for mi := len(minutes) - 1; mi >= 0; mi-- {
			wall := dayStart.Add(time.Duration(hours[hi])*time.Hour + time.Duration(minutes[mi])*time.Minute)
			if fast {
				// Default-shaped fast path: loop the segments
				// directly, as before policies existed.
				for i := range segments {
					candidate, ok := segmentCandidate(wall, segments, i)
					if !ok {
						continue
					}
					if candidate.Before(before) && laterOccurrence(candidate, best) {
						best = candidate
					}
					if firstOnly {
						break
					}
				}
				continue
			}
			s.eachWallCandidate(wall, segments, func(candidate time.Time) {
				if candidate.Before(before) && laterOccurrence(candidate, best) {
					best = candidate
				}
			})
		}
	}
	return best.UTC()
}

func (f parsedField) contains(value int) bool {
	return f.mask&(1<<uint(value)) != 0
}

// matchesDay reports whether a day-of-month/weekday pair in a selected
// month matches the day fields under the star/AND versus
// restricted/OR rule (see the package doc); a stepped star field's
// value set still restricts ("*/2 * MON" is odd-date Mondays).
func (s *Schedule) matchesDay(day, weekday int) bool {
	dayOfMonth := s.fields[dayOfMonthField]
	dayOfWeek := s.fields[dayOfWeekField]
	dayOfMonthMatches := dayOfMonth.contains(day)
	dayOfWeekMatches := dayOfWeek.contains(weekday)
	if dayOfMonth.star || dayOfWeek.star {
		return dayOfMonthMatches && dayOfWeekMatches
	}
	return dayOfMonthMatches || dayOfWeekMatches
}

// daysInMonth returns the number of days in the given month and year.
func daysInMonth(year, month int) int {
	if month == int(time.February) && !isLeapYear(year) {
		return 28
	}
	return maxDayOfMonth[month-1]
}

func isLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

// nextOnDay returns the earliest occurrence on one matching wall-clock
// date strictly after after, in UTC. The date's offset segments are
// resolved once, so the hour/minute combinations cost only arithmetic
// however many of them fall in a gap or at or before after.
//
// Under each segment's offset a wall time maps to one candidate
// instant, which occurs exactly when it lies inside that segment: a
// wall time in a spring-forward gap (or on a skipped day) yields no
// candidate of its own, and an ambiguous fall-back wall time yields
// one per segment. The fold policy selects among occurring candidates
// and the gap policy decides a wall time with none (see
// eachWallCandidate). On a date with an
// offset transition every combination is examined and the earliest candidate
// strictly after after wins, because wall order is not instant order
// across a fold: examining 01:00 before 01:59 in wall order encounters
// the second fold of 01:00 (06:00Z) before the earlier first fold of
// 01:59 (05:59Z), so returning the first candidate past after in wall
// order would skip occurrences. On a single-segment date candidates
// ascend with wall time, so the first candidate past after is the earliest,
// and a date lying wholly at or before after (the previous date a
// both-folds search examines) needs no scan at all.
func (s *Schedule) nextOnDay(year int, month time.Month, day int, after time.Time) time.Time {
	dayStart := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	segments := dayOffsetSegments(dayStart, s.location)
	if len(segments) == 1 {
		return s.nextSingleSegment(dayStart, segments, after)
	}
	var best time.Time
	fast := s.defaultShaped()
	firstOnly := s.selection == foldFirstOnly
	for _, hour := range s.fields[hourField].values {
		for _, minute := range s.fields[minuteField].values {
			wall := dayStart.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
			if fast {
				for i := range segments {
					candidate, ok := segmentCandidate(wall, segments, i)
					if !ok {
						continue
					}
					if candidate.After(after) && earlierOccurrence(candidate, best) {
						best = candidate
					}
					if firstOnly {
						break
					}
				}
				continue
			}
			s.eachWallCandidate(wall, segments, func(candidate time.Time) {
				if candidate.After(after) && earlierOccurrence(candidate, best) {
					best = candidate
				}
			})
		}
	}
	return best.UTC()
}

// Zero means no occurrence, so any nonzero candidate beats it in
// either direction, including occurrences before year 1.
func earlierOccurrence(candidate, best time.Time) bool {
	return !candidate.IsZero() && (best.IsZero() || candidate.Before(best))
}

func laterOccurrence(candidate, best time.Time) bool {
	return !candidate.IsZero() && (best.IsZero() || candidate.After(best))
}

// offsetSegment is a span of instants over which a location's UTC
// offset is constant: offset applies from start until the next
// segment's start. The first segment's start is the probe window's
// start and it is treated as extending before it; the last segment
// extends indefinitely.
type offsetSegment struct {
	start  time.Time
	offset int
}

// dayOffsetSegments resolves the UTC-offset segments covering every
// instant a wall time on the date starting at dayStart (a UTC
// container for the wall date) can map to. A wall time w at offset o
// is the instant w-o, and IANA offsets lie within a day of UTC
// (historically about -16h to +15h, including dateline moves), so
// those instants lie between 24h before and 48h after dayStart.
// Segments are resolved exactly with time.Time.ZoneBounds, walking
// zone ends across that window: every offset transition in the
// window becomes a segment, however close together transitions are.
// A transition that only renames the zone, keeping the offset, does
// not affect wall times and needs no segment. The walk stops at a
// zero zone end (UTC and fixed zones), at a zone end past the window,
// and at a zone end that does not advance past the cursor: runtime
// data for zones without a POSIX tail ends its explicit transitions
// at a sentinel whose zone end equals its start (Africa/Cairo at
// 2040-12-31), after which the last offset applies indefinitely.
//
// This replaced 12h offset probing with binary search after a
// differential spike across all 343 catalog zones (111306
// transition-adjacent and sampled windows, 1800-2200 transitions plus
// far-future samples) found zero disagreements and ZoneBounds roughly
// three times faster. The differential test keeps probing as the
// reference and lets a minute-sampled oracle decide any disagreement.
func dayOffsetSegments(dayStart time.Time, location *time.Location) []offsetSegment {
	windowStart := dayStart.Add(-24 * time.Hour)
	windowEnd := dayStart.Add(48 * time.Hour)
	_, offset := windowStart.In(location).Zone()
	segments := make([]offsetSegment, 1, 2)
	segments[0] = offsetSegment{start: windowStart, offset: offset}
	cursor := windowStart
	for {
		_, zoneEnd := cursor.In(location).ZoneBounds()
		if zoneEnd.IsZero() || !zoneEnd.After(cursor) || zoneEnd.After(windowEnd) {
			break
		}
		_, offset = zoneEnd.In(location).Zone()
		if offset != segments[len(segments)-1].offset {
			segments = append(segments, offsetSegment{start: zoneEnd.UTC(), offset: offset})
		}
		cursor = zoneEnd
	}
	return segments
}

// Matches reports whether instant is an occurrence of the schedule.
// Alignment is by local wall time: the instant's local second and
// nanosecond must be zero (gap-shifted occurrences below are the
// exception), so a historical offset with seconds (for example
// midnight in Europe/Paris in 1890, 23:50:39Z) still matches.
// A repeated wall time matches at the instants the fold policy selects
// (by default both for star minute or hour fields, only the first when
// both are fixed), exactly as Next enumerates occurrences. A
// gap-shifted occurrence matches at its shifted instant, whose local
// wall time is the scheduled wall time moved by the length of the gap
// and need not itself satisfy the fields; when that gap length is not
// a whole number of minutes, its local second need not be zero either.
// Only the instant matters, never the location attached to it. The
// reserved zero instant never matches.
func (s *Schedule) Matches(instant time.Time) bool {
	s.mustValid()
	if instant.IsZero() {
		return false
	}
	if s.options.Gap != GapSkip {
		return s.matchesShifted(instant)
	}
	local := instant.In(s.location)
	if local.Second() != 0 || local.Nanosecond() != 0 {
		return false
	}
	if !s.fields[minuteField].contains(local.Minute()) ||
		!s.fields[hourField].contains(local.Hour()) ||
		!s.fields[monthField].contains(int(local.Month())) ||
		!s.matchesDay(local.Day(), int(local.Weekday())) {
		return false
	}
	if s.selection == foldEvery {
		return true
	}
	// A first- or second-fold schedule matches only at the selected
	// instant of a repeated wall time, so the instant must be one of
	// the candidates the fold policy selects for its wall time under
	// the date's offset segments (the same candidate rule nextOnDay
	// applies).
	year, month, day := local.Date()
	dayStart := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	wall := dayStart.Add(time.Duration(local.Hour())*time.Hour + time.Duration(local.Minute())*time.Minute)
	matched := false
	s.eachWallCandidate(wall, dayOffsetSegments(dayStart, s.location), func(candidate time.Time) {
		if candidate.Equal(instant) {
			matched = true
		}
	})
	return matched
}

// matchesShifted is Matches for a gap-shifted schedule. The shifted
// instant's local reading can fall on the wall date before or after
// the scheduled wall date (a fully skipped day shifts by a day), and
// its local second need not be zero when the gap length is not a
// whole number of minutes, so field alignment on the local reading
// cannot decide it. Instead the candidate wall times are derived
// from the instant: an occurrence instant is its wall time read at
// one of the neighboring segment offsets (the segment offset for a
// wall time that occurs, the pre-transition offset for a forward
// shift, the post-transition offset for a backward shift), so each
// distinct offset around the instant yields one candidate wall time
// to check against the fields and the candidate rule Next applies.
func (s *Schedule) matchesShifted(instant time.Time) bool {
	local := instant.In(s.location)
	year, month, day := local.Date()
	dayStart := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	for _, segment := range dayOffsetSegments(dayStart, s.location) {
		wall := instant.UTC().Add(time.Duration(segment.offset) * time.Second)
		if wall.Second() != 0 || wall.Nanosecond() != 0 {
			continue
		}
		wallYear, wallMonth, wallDay := wall.Date()
		if !s.fields[minuteField].contains(wall.Minute()) ||
			!s.fields[hourField].contains(wall.Hour()) ||
			!s.fields[monthField].contains(int(wallMonth)) ||
			!s.matchesDay(wallDay, int(wall.Weekday())) {
			continue
		}
		wallStart := time.Date(wallYear, wallMonth, wallDay, 0, 0, 0, 0, time.UTC)
		matched := false
		s.eachWallCandidate(wall, dayOffsetSegments(wallStart, s.location), func(candidate time.Time) {
			if candidate.Equal(instant) {
				matched = true
			}
		})
		if matched {
			return true
		}
	}
	return false
}

// nextSingleSegment is nextOnDay for a date with one offset segment:
// candidates ascend with wall time, so the first past after wins, and
// a date lying wholly at or before after needs no scan. Every policy
// agrees here, since each wall time occurs exactly once.
func (s *Schedule) nextSingleSegment(dayStart time.Time, segments []offsetSegment, after time.Time) time.Time {
	if !dayStart.Add(24*time.Hour - time.Duration(segments[0].offset)*time.Second).After(after) {
		return time.Time{}
	}
	for _, hour := range s.fields[hourField].values {
		for _, minute := range s.fields[minuteField].values {
			wall := dayStart.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
			candidate, _ := segmentCandidate(wall, segments, 0)
			if candidate.After(after) && !candidate.IsZero() {
				return candidate.UTC()
			}
		}
	}
	return time.Time{}
}

// prevSingleSegment mirrors nextSingleSegment in reverse.
func (s *Schedule) prevSingleSegment(dayStart time.Time, segments []offsetSegment, before time.Time) time.Time {
	if !dayStart.Add(-time.Duration(segments[0].offset) * time.Second).Before(before) {
		return time.Time{}
	}
	hours := s.fields[hourField].values
	minutes := s.fields[minuteField].values
	for hi := len(hours) - 1; hi >= 0; hi-- {
		for mi := len(minutes) - 1; mi >= 0; mi-- {
			wall := dayStart.Add(time.Duration(hours[hi])*time.Hour + time.Duration(minutes[mi])*time.Minute)
			candidate, _ := segmentCandidate(wall, segments, 0)
			if candidate.Before(before) && !candidate.IsZero() {
				return candidate.UTC()
			}
		}
	}
	return time.Time{}
}

// defaultShaped reports whether the schedule's policies reduce to
// the pre-policy candidate rule (gap wall times skipped, fold
// instants first-only or every), so nextOnDay and prevOnDay can loop
// the segments directly instead of collecting candidates.
func (s *Schedule) defaultShaped() bool {
	return s.options.Gap == GapSkip && s.selection != foldSecondOnly
}

// eachWallCandidate emits the occurrence instants of one wall time
// (a UTC container at minute precision) under the date's offset
// segments, applying the fold and gap policies. A wall time that
// occurs once emits that instant under every fold policy. A repeated
// wall time emits its first, second or every instant per the fold
// policy. A wall time in a gap emits nothing under GapSkip, or the
// instant shifted by the length of the gap under GapShiftForward
// (the wall time read at the pre-transition offset, landing after
// the transition) and GapShiftBackward (read at the post-transition
// offset, landing before it).
func (s *Schedule) eachWallCandidate(wall time.Time, segments []offsetSegment, emit func(time.Time)) {
	var valid [4]time.Time
	var extra []time.Time
	count := 0
	for i := range segments {
		candidate, ok := segmentCandidate(wall, segments, i)
		if !ok {
			continue
		}
		if count < len(valid) {
			valid[count] = candidate
		} else {
			extra = append(extra, candidate)
		}
		count++
	}
	if count == 0 {
		if candidate, ok := s.gapCandidate(wall, segments); ok {
			emit(candidate)
		}
		return
	}
	at := func(index int) time.Time {
		if index < len(valid) {
			return valid[index]
		}
		return extra[index-len(valid)]
	}
	switch s.selection {
	case foldEvery:
		for index := 0; index < count; index++ {
			emit(at(index))
		}
	case foldSecondOnly:
		if count == 1 {
			emit(at(0))
		} else {
			emit(at(1))
		}
	case foldFirstOnly:
		emit(at(0))
	}
}

// gapCandidate returns the shifted instant of a wall time that falls
// in a spring-forward gap between two offset segments, under the gap
// policy. The gap is the wall interval the transition jumps over:
// from the transition instant read at the old offset to the same
// instant read at the new, larger offset.
func (s *Schedule) gapCandidate(wall time.Time, segments []offsetSegment) (time.Time, bool) {
	if s.options.Gap == GapSkip {
		return time.Time{}, false
	}
	for i := 0; i+1 < len(segments); i++ {
		before, after := segments[i].offset, segments[i+1].offset
		if after <= before {
			continue
		}
		transition := segments[i+1].start
		gapStart := transition.Add(time.Duration(before) * time.Second)
		gapEnd := transition.Add(time.Duration(after) * time.Second)
		if wall.Before(gapStart) || !wall.Before(gapEnd) {
			continue
		}
		if s.options.Gap == GapShiftForward {
			return wall.Add(-time.Duration(before) * time.Second), true
		}
		return wall.Add(-time.Duration(after) * time.Second), true
	}
	return time.Time{}, false
}

// segmentCandidate maps a wall time under segments[i]'s offset and
// reports whether that instant actually occurs in the segment: a wall
// time in a spring-forward gap (or on a skipped day) yields no
// candidate, and an ambiguous fall-back wall time yields one per
// segment. The first segment extends before the probe window and the
// last indefinitely.
func segmentCandidate(wall time.Time, segments []offsetSegment, i int) (time.Time, bool) {
	candidate := wall.Add(-time.Duration(segments[i].offset) * time.Second)
	if i > 0 && candidate.Before(segments[i].start) {
		return time.Time{}, false
	}
	if i+1 < len(segments) && !candidate.Before(segments[i+1].start) {
		return time.Time{}, false
	}
	return candidate, true
}
