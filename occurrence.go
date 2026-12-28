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
// at the reference time's local date: one date earlier for a
// both-folds schedule, whose second-fold occurrence can belong to the
// previous wall date when the ambiguous interval crosses midnight
// (America/Goose_Bay fell back 00:01 to 23:01 in 2010, so an
// every-minute schedule anchored at 00:00 first-fold next fires at
// 23:01 second-fold on the previous date); within each matching date
// it walks the sorted hour/minute combinations. Wall times in a
// daylight-saving gap have no instant and are skipped that day.
// Ambiguous wall times during fall-back fire at both instants when the
// minute or hour field carries the star bit, keeping an every-minute
// or hourly cadence through the repeated hour, and at their earlier
// instant only when both fields are fixed, so a fixed-time schedule
// runs once even when the reference time sits inside the repeated hour.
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
	if s.bothFolds() {
		// A second-fold occurrence on the previous wall date can
		// still lie ahead when the ambiguous interval crosses
		// midnight; examine that date too. The offset starts at -1
		// so the horizon still ends one Gregorian cycle after the
		// reference date.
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
	monthMask := s.fields[monthField].mask
	var best time.Time
	found := false
	for offset <= horizon {
		if found && !time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Add(-24*time.Hour).Before(best) {
			// Every candidate on this and later wall dates is at
			// or after best (see the bound above), so best is the
			// earliest occurrence. Adjacent dates that overlap
			// best in instant order have already been compared.
			return best
		}
		if monthMask&(1<<uint(month)) == 0 {
			skip := daysInMonth(year, int(month)) - day + 1
			offset += skip
			weekday = (weekday + skip) % 7
			day = 1
			month++
			if month > time.December {
				month = time.January
				year++
			}
			continue
		}
		if s.matchesDay(day, weekday) {
			if instant, ok := s.nextOnDay(year, month, day, after); ok && (!found || instant.Before(best)) {
				best, found = instant, true
			}
		}
		offset++
		weekday = (weekday + 1) % 7
		day++
		if day > daysInMonth(year, int(month)) {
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
// first-fold on the next date). Gap and fold rules are
// exactly Next's: gap wall times do not occur, ambiguous wall times
// occur at both instants when the minute or hour field carries the star
// bit, and at their earlier instant only when both fields are fixed.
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
	// Next where only both-folds schedules need the earlier date.
	next := time.Date(year, month, day+1, 0, 0, 0, 0, time.UTC)
	year, month, day = next.Date()
	weekday = (weekday + 1) % 7
	offset := 1
	monthMask := s.fields[monthField].mask
	var best time.Time
	found := false
	for offset >= -horizon {
		if found && prevDateExhausted(time.Date(year, month, day, 0, 0, 0, 0, time.UTC), best) {
			return best
		}
		if monthMask&(1<<uint(month)) == 0 {
			skip := day
			offset -= skip
			weekday = ((weekday-skip)%7 + 7) % 7
			month--
			if month < time.January {
				month = time.December
				year--
			}
			day = daysInMonth(year, int(month))
			continue
		}
		if s.matchesDay(day, weekday) {
			if instant, ok := s.prevOnDay(year, month, day, before); ok && (!found || instant.After(best)) {
				best, found = instant, true
			}
		}
		offset--
		weekday = (weekday + 6) % 7
		day--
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
func (s *Schedule) prevOnDay(year int, month time.Month, day int, before time.Time) (time.Time, bool) {
	dayStart := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	segments := dayOffsetSegments(dayStart, s.location)
	if len(segments) == 1 &&
		!dayStart.Add(-time.Duration(segments[0].offset)*time.Second).Before(before) {
		return time.Time{}, false
	}
	bothFolds := s.bothFolds()
	var best time.Time
	found := false
	hours := s.fields[hourField].values
	minutes := s.fields[minuteField].values
	for hi := len(hours) - 1; hi >= 0; hi-- {
		for mi := len(minutes) - 1; mi >= 0; mi-- {
			wall := dayStart.Add(time.Duration(hours[hi])*time.Hour + time.Duration(minutes[mi])*time.Minute)
			for i := range segments {
				candidate, ok := segmentCandidate(wall, segments, i)
				if !ok {
					continue
				}
				if isPrevCandidate(candidate, before, best, found) {
					best, found = candidate, true
					if len(segments) == 1 {
						return best.UTC(), true
					}
				}
				if !bothFolds {
					break
				}
			}
		}
	}
	return best.UTC(), found
}

// isPrevCandidate reports whether candidate is a supported occurrence
// strictly before before that beats the best found so far. The zero
// instant is the absence sentinel, never an occurrence.
func isPrevCandidate(candidate, before, best time.Time, found bool) bool {
	return !candidate.IsZero() && candidate.Before(before) && (!found || candidate.After(best))
}

// matchesDay reports whether a day-of-month/weekday pair in a selected
// month matches the day fields under the star/AND versus
// restricted/OR rule (see the package doc); a stepped star field's
// value set still restricts ("*/2 * MON" is odd-date Mondays).
func (s *Schedule) matchesDay(day, weekday int) bool {
	dayOfMonth := s.fields[dayOfMonthField]
	dayOfWeek := s.fields[dayOfWeekField]
	dayOfMonthMatches := dayOfMonth.mask&(1<<uint(day)) != 0
	dayOfWeekMatches := dayOfWeek.mask&(1<<uint(weekday)) != 0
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
// candidate, and an ambiguous fall-back wall time yields one per
// segment. Both-folds schedules consider every occurring candidate;
// fixed-time schedules only the first (see foldMode). On a date with an
// offset transition every combination is examined and the earliest candidate
// strictly after after wins, because wall order is not instant order
// across a fold: examining 01:00 before 01:59 in wall order encounters
// the second fold of 01:00 (06:00Z) before the earlier first fold of
// 01:59 (05:59Z), so returning the first candidate past after in wall
// order would skip occurrences. On a single-segment date candidates
// ascend with wall time, so the first candidate past after is the earliest,
// and a date lying wholly at or before after (the previous date a
// both-folds search examines) needs no scan at all.
func (s *Schedule) nextOnDay(year int, month time.Month, day int, after time.Time) (time.Time, bool) {
	dayStart := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	segments := dayOffsetSegments(dayStart, s.location)
	if len(segments) == 1 &&
		!dayStart.Add(24*time.Hour-time.Duration(segments[0].offset)*time.Second).After(after) {
		return time.Time{}, false
	}
	bothFolds := s.bothFolds()
	var best time.Time
	found := false
	for _, hour := range s.fields[hourField].values {
		for _, minute := range s.fields[minuteField].values {
			wall := dayStart.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
			for i := range segments {
				candidate, ok := segmentCandidate(wall, segments, i)
				if !ok {
					continue
				}
				if isOccurrenceCandidate(candidate, after, best, found) {
					best, found = candidate, true
					if len(segments) == 1 {
						return best.UTC(), true
					}
				}
				if !bothFolds {
					break
				}
			}
		}
	}
	return best.UTC(), found
}

// isOccurrenceCandidate reports whether candidate is a supported
// occurrence strictly after after that beats the best found so far.
// The zero instant is the absence sentinel, never an occurrence, even
// for anchors before it.
func isOccurrenceCandidate(candidate, after, best time.Time, found bool) bool {
	return !candidate.IsZero() && candidate.After(after) && (!found || candidate.Before(best))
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
// nanosecond must be zero, so a historical offset with seconds (for
// example midnight in Europe/Paris in 1890, 23:50:39Z) still matches.
// A repeated wall time matches at both instants when the minute or
// hour field carries the star bit, and only at its first instant when
// both are fixed, exactly as Next enumerates occurrences. The reserved
// zero instant never matches.
func (s *Schedule) Matches(instant time.Time) bool {
	s.mustValid()
	if instant.IsZero() {
		return false
	}
	local := instant.In(s.location)
	if local.Second() != 0 || local.Nanosecond() != 0 {
		return false
	}
	if s.fields[minuteField].mask&(1<<uint(local.Minute())) == 0 ||
		s.fields[hourField].mask&(1<<uint(local.Hour())) == 0 ||
		s.fields[monthField].mask&(1<<uint(local.Month())) == 0 ||
		!s.matchesDay(local.Day(), int(local.Weekday())) {
		return false
	}
	if s.bothFolds() {
		return true
	}
	// Fixed fields fire only at the first instant of a repeated wall
	// time, so the instant must be the earliest candidate for its wall
	// time under the date's offset segments (the same candidate rule
	// nextOnDay applies).
	return s.firstWallCandidate(local).Equal(instant)
}

// firstWallCandidate returns the earliest instant with the given local
// wall time (minute precision) in the schedule's timezone.
func (s *Schedule) firstWallCandidate(local time.Time) time.Time {
	year, month, day := local.Date()
	dayStart := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	wall := dayStart.Add(time.Duration(local.Hour())*time.Hour + time.Duration(local.Minute())*time.Minute)
	segments := dayOffsetSegments(dayStart, s.location)
	// Valid candidates lie in disjoint chronological segment
	// intervals, so they ascend in segment order and the first valid
	// candidate is the earliest.
	var first time.Time
	for i := range segments {
		if candidate, ok := segmentCandidate(wall, segments, i); ok {
			first = candidate
			break
		}
	}
	return first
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
