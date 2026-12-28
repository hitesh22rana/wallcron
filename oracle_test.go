package wallcron_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestNextOracleSweep compares Next against a brute-force oracle that
// scans instants minute by minute and takes the first matching firing
// instant strictly after the anchor, applying the fold split: a star
// minute or hour field fires at both instants of a repeated wall time,
// fixed fields only at the first. Anchors step across transition
// weekends in zones with sub-hour, multi-hour, midnight and full-day
// shifts, where wall-clock and instant orderings diverge.
func TestNextOracleSweep(t *testing.T) {
	utc := time.UTC
	cases := []struct {
		timezone   string
		expression string
		start      time.Time
	}{
		{"Pacific/Chatham", "15 3 * * *", time.Date(2026, 4, 3, 0, 0, 0, 0, utc)},
		{"Pacific/Chatham", "15 3 * * *", time.Date(2026, 9, 25, 0, 0, 0, 0, utc)},
		{"Australia/Lord_Howe", "45 1 * * *", time.Date(2026, 4, 3, 0, 0, 0, 0, utc)},
		{"Australia/Lord_Howe", "15 2 * * *", time.Date(2026, 10, 2, 0, 0, 0, 0, utc)},
		{"Australia/Lord_Howe", "30 1 * * *", time.Date(2026, 10, 2, 0, 0, 0, 0, utc)},
		{"Asia/Beirut", "30 0 * * *", time.Date(2026, 3, 27, 0, 0, 0, 0, utc)},
		{"Asia/Beirut", "30 1 * * *", time.Date(2026, 3, 27, 0, 0, 0, 0, utc)},
		{"Asia/Beirut", "30 23 * * *", time.Date(2026, 10, 23, 0, 0, 0, 0, utc)},
		{"Africa/Cairo", "30 0 * * *", time.Date(2026, 4, 22, 0, 0, 0, 0, utc)},
		{"Africa/Cairo", "30 23 * * *", time.Date(2026, 10, 27, 0, 0, 0, 0, utc)},
		{"Antarctica/Troll", "0 2 * * *", time.Date(2026, 3, 27, 0, 0, 0, 0, utc)},
		{"Antarctica/Troll", "0 2 * * *", time.Date(2026, 10, 23, 0, 0, 0, 0, utc)},
		{"America/New_York", "30 2 * * *", time.Date(2026, 3, 6, 0, 0, 0, 0, utc)},
		{"America/New_York", "30 1 * * *", time.Date(2026, 10, 30, 0, 0, 0, 0, utc)},
		{"America/New_York", "* * * * *", time.Date(2026, 10, 31, 0, 0, 0, 0, utc)},
		{"Pacific/Apia", "0 0 * * *", time.Date(2011, 12, 28, 0, 0, 0, 0, utc)},
		{"Pacific/Apia", "30 23 * * *", time.Date(2011, 12, 28, 0, 0, 0, 0, utc)},
		{"Africa/Casablanca", "30 2 * * *", time.Date(2026, 2, 13, 0, 0, 0, 0, utc)},
		{"Africa/Casablanca", "30 2 * * *", time.Date(2026, 3, 20, 0, 0, 0, 0, utc)},
		{"Australia/Sydney", "30 2 * * *", time.Date(2026, 4, 3, 0, 0, 0, 0, utc)},
		{"Australia/Sydney", "30 2 * * *", time.Date(2026, 10, 2, 0, 0, 0, 0, utc)},
		{"Europe/London", "30 1 * * *", time.Date(2026, 3, 27, 0, 0, 0, 0, utc)},
		{"Europe/London", "30 1 * * *", time.Date(2026, 10, 23, 0, 0, 0, 0, utc)},
		{"America/Santiago", "30 23 * * *", time.Date(2026, 4, 2, 0, 0, 0, 0, utc)},
		{"America/Santiago", "30 0 * * *", time.Date(2026, 9, 3, 0, 0, 0, 0, utc)},
		{"Pacific/Norfolk", "45 1 * * *", time.Date(2026, 4, 3, 0, 0, 0, 0, utc)},
		{"Pacific/Norfolk", "15 2 * * *", time.Date(2026, 10, 2, 0, 0, 0, 0, utc)},
		// Both-folds schedules across folds, including a
		// midnight-crossing ambiguous interval (Goose Bay 2010)
		// and a sub-hour fold (Lord Howe).
		{"America/New_York", "0 * * * *", time.Date(2026, 10, 31, 0, 0, 0, 0, utc)},
		{"America/New_York", "*/5 * * * *", time.Date(2026, 10, 31, 0, 0, 0, 0, utc)},
		{"America/New_York", "*/5 1 * * *", time.Date(2026, 10, 31, 0, 0, 0, 0, utc)},
		{"Australia/Lord_Howe", "* * * * *", time.Date(2026, 4, 3, 0, 0, 0, 0, utc)},
		{"America/Goose_Bay", "* * * * *", time.Date(2010, 11, 6, 0, 0, 0, 0, utc)},
		{"America/Goose_Bay", "30 23 * * *", time.Date(2010, 11, 6, 0, 0, 0, 0, utc)},
		{"Europe/Paris", "0 0 * * *", time.Date(1890, 1, 1, 0, 0, 0, 0, utc)},
	}
	for _, tc := range cases {
		for step := 0; step < 17; step++ {
			after := tc.start.Add(time.Duration(step) * 6 * time.Hour)
			got := mustNext(t, tc.expression, tc.timezone, after)
			want := oracleNext(t, tc.expression, tc.timezone, after)
			if !got.Equal(want) {
				t.Errorf("NextAfter(%q, %q, %s) = %s, oracle %s", tc.expression, tc.timezone, after, got, want)
			}
		}
	}
}

// oracleField is one numeric cron field expanded for the oracle. Only
// the forms used by the sweep (numbers, "*", steps, ranges, lists) are
// supported.
type oracleField struct {
	values map[int]bool
	star   bool
}

func parseOracleField(t *testing.T, field string, lowBound, highBound int) oracleField {
	t.Helper()
	// A field starting with "*" carries the star bit, stepped or not.
	parsed := oracleField{values: make(map[int]bool), star: strings.HasPrefix(field, "*")}
	for _, item := range strings.Split(field, ",") {
		rangePart, stepPart, hasStep := strings.Cut(item, "/")
		step := 1
		if hasStep {
			value, err := strconv.Atoi(stepPart)
			if err != nil {
				t.Fatalf("oracle field %q: %v", field, err)
			}
			step = value
		}
		low, high := lowBound, highBound
		switch {
		case rangePart == "*":
		case strings.Contains(rangePart, "-"):
			lowToken, highToken, _ := strings.Cut(rangePart, "-")
			var err error
			if low, err = strconv.Atoi(lowToken); err != nil {
				t.Fatalf("oracle field %q: %v", field, err)
			}
			if high, err = strconv.Atoi(highToken); err != nil {
				t.Fatalf("oracle field %q: %v", field, err)
			}
		default:
			value, err := strconv.Atoi(rangePart)
			if err != nil {
				t.Fatalf("oracle field %q: %v", field, err)
			}
			low = value
			if !hasStep {
				high = value
			}
		}
		for value := low; value <= high; value += step {
			parsed.values[value] = true
		}
	}
	return parsed
}

// oracleNext scans wall-minute candidate instants from before the anchor
// and returns the first matching firing instant strictly after it.
// For a fixed-time schedule (neither minute nor hour field carries the
// star bit) wall minutes already seen are remembered so a repeated
// wall time counts only at its first instant; a star minute or hour
// field fires at both instants, so nothing is deduplicated. The
// lookback exceeds the longest fold in the sweep zones (Troll's two
// hours), so first passes are recorded before their second pass can
// be mistaken for an occurrence.
func oracleNext(t *testing.T, expression, timezone string, after time.Time) time.Time {
	t.Helper()
	location, err := time.LoadLocation(timezone)
	if err != nil {
		t.Fatalf("LoadLocation(%q): %v", timezone, err)
	}
	bounds := [][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 6}}
	tokens := strings.Fields(expression)
	if len(tokens) != len(bounds) {
		t.Fatalf("oracle expression %q: want five fields", expression)
	}
	fields := make([]oracleField, len(tokens))
	for i, token := range tokens {
		fields[i] = parseOracleField(t, token, bounds[i][0], bounds[i][1])
	}

	bothFolds := fields[0].star || fields[1].star
	seen := make(map[int64]bool)
	start := after.Add(-8 * time.Hour).Truncate(time.Minute)
	end := after.Add(72 * time.Hour)
	for minuteStart := start; !minuteStart.After(end); minuteStart = minuteStart.Add(time.Minute) {
		for _, instant := range minuteCandidates(minuteStart, location) {
			if instant.After(end) {
				continue
			}
			local := instant.In(location)
			if local.Second() != 0 {
				continue
			}
			if !bothFolds {
				wallMinute := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), 0, 0, time.UTC).Unix()
				if seen[wallMinute] {
					continue
				}
				seen[wallMinute] = true
			}
			if instant.After(after) && oracleMatches(fields, local) {
				return instant.UTC()
			}
		}
	}
	t.Fatalf("oracle found no occurrence of %q in %q after %s", expression, timezone, after)
	return time.Time{}
}

// minuteCandidates returns the instants in the UTC minute starting at
// minuteStart whose local second is zero: normally one, at a phase
// set by the zone offset's seconds component (historical zones such
// as Europe/Paris before 1911 align to UTC second 39). A transition
// inside the minute can change the phase, so both the offset at the
// minute's start and at its end contribute a candidate; callers
// filter on local second zero, discarding any candidate a transition
// invalidated.
func minuteCandidates(minuteStart time.Time, location *time.Location) []time.Time {
	phases := make(map[int]bool)
	for _, probe := range []time.Time{minuteStart, minuteStart.Add(59 * time.Second)} {
		_, offset := probe.In(location).Zone()
		phases[(60-offset%60)%60] = true
	}
	candidates := make([]time.Time, 0, len(phases))
	for phase := range phases {
		candidates = append(candidates, minuteStart.Add(time.Duration(phase)*time.Second))
	}
	slices.SortFunc(candidates, func(a, b time.Time) int { return a.Compare(b) })
	return candidates
}

// TestMinuteCandidatesTransitionMinute pins the two-phase path:
// Europe/Paris dropped its +00:09:21 offset at 1911-03-10T23:50:39Z,
// inside one UTC minute, so that minute contributes both the old
// phase (second 39) and the new phase (second 0). The transition
// instant itself already carries the new offset, so the phase-39
// candidate lands at local second 39 and callers filter it out.
func TestMinuteCandidatesTransitionMinute(t *testing.T) {
	location, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	minuteStart := time.Date(1911, 3, 10, 23, 50, 0, 0, time.UTC)
	want := []time.Time{minuteStart, minuteStart.Add(39 * time.Second)}
	got := minuteCandidates(minuteStart, location)
	if len(got) != len(want) || !got[0].Equal(want[0]) || !got[1].Equal(want[1]) {
		t.Errorf("minuteCandidates(transition minute) = %v, want %v", got, want)
	}
	if local := got[1].In(location); local.Second() != 39 {
		t.Errorf("phase-39 candidate local = %s, want second 39 under the new offset", local)
	}
}

func oracleMatches(fields []oracleField, local time.Time) bool {
	if !fields[0].values[local.Minute()] || !fields[1].values[local.Hour()] || !fields[3].values[int(local.Month())] {
		return false
	}
	dayOfMonthMatches := fields[2].values[local.Day()]
	dayOfWeekMatches := fields[4].values[int(local.Weekday())]
	if fields[2].star || fields[4].star {
		return dayOfMonthMatches && dayOfWeekMatches
	}
	return dayOfMonthMatches || dayOfWeekMatches
}
