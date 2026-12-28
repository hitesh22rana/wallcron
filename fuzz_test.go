package wallcron_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

// FuzzParse properties: ParseWithOptions never panics on input, for
// any fold/gap policy inputs; a parsed schedule round-trips through
// Expression/Timezone/Options and through JSON and text
// serialization to an Equal schedule with an identical Canonical,
// preserved expression spelling and canonical timezone; Next is strictly after the anchor or zero;
// Prev is strictly before the anchor and matching (in the schedule location representation too), or zero; NextN
// and a bounded Between agree step for step with a repeated-Next
// cursor, including exhaustion below the bound and NextN never
// returning more than requested, are strictly increasing and
// matching, and Between stays inside (anchor, end];
// equivalence is reflexive and symmetric and agrees with
// canonical-string equality; and package-level CanonicalWithOptions
// (catalog only) succeeds exactly when the expression and timezone
// are valid, so a ParseWithOptions failure alongside a
// CanonicalWithOptions success is only ever ErrTimezoneUnavailable. Canonical strings are not parseable and no
// property pretends otherwise.
func FuzzParse(f *testing.F) {
	seeds := []struct {
		expression, timezone, otherExpression, otherTimezone string
		fold, gap                                            int
		seconds                                              bool
	}{
		{"* * * * *", "UTC", "0-59 0-23 * * *", "Etc/UTC", 0, 0, false},
		{"30 9 * * MON-FRI", "Asia/Kolkata", "30 9 * * 1-5", "asia/kolkata", 3, 1, false},
		{"@daily", "", "0 0 * * *", "UTC", 0, 0, false},
		{"*/5,0 1 * * *", "America/New_York", "0,*/5 1 * * *", "America/New_York", 2, 2, false},
		{"0 0 30 2 *", "UTC", "* * 31 4 *", "UTC", 1, 1, false},
		{"* 2 1-7 10 */7", "Australia/Sydney", "0 0 31 4 *", "Australia/Sydney", 0, 1, false},
		{"0 0 29 2 */7", "Europe/Paris", "0 0 29 2 0", "Europe/Berlin", 3, 2, false},
		{"not a cron expression", "Mars/Olympus", "@DAILY", "Local", 9, -1, false},
		{"", "", "@every 1h", "Local", 0, 0, false},
		{"0 0 * * 7", "us/eastern", "0 0 * * SUN", "America/New_York", 2, 0, false},
		{"15 30 9 * * *", "America/New_York", "0 30 9 * * *", "America/New_York", 0, 1, true},
		{"*/20 * 1 * * *", "America/New_York", "0,20,40 * 1 * * *", "America/New_York", 3, 2, true},
		{"@daily", "UTC", "0 0 0 * * *", "UTC", 0, 0, true},
		{"15 30 9 * * *", "UTC", "30 9 * * *", "UTC", 0, 0, false},
	}
	for _, seed := range seeds {
		f.Add(seed.expression, seed.timezone, seed.otherExpression, seed.otherTimezone, seed.fold, seed.gap, seed.seconds)
	}
	anchor := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, expression, timezone, otherExpression, otherTimezone string, fold, gap int, seconds bool) {
		options := wallcron.Options{
			Fold:    wallcron.FoldPolicy(((fold % 4) + 4) % 4),
			Gap:     wallcron.GapPolicy(((gap % 3) + 3) % 3),
			Seconds: seconds,
		}
		schedule, err := wallcron.ParseWithOptions(expression, timezone, options)
		canonical, canonicalErr := wallcron.CanonicalWithOptions(expression, timezone, options)
		if err != nil {
			if schedule != nil {
				t.Fatalf("ParseWithOptions(%q, %q, %+v) returned schedule and error %v", expression, timezone, options, err)
			}
			if canonicalErr == nil && !errors.Is(err, wallcron.ErrTimezoneUnavailable) {
				t.Fatalf("ParseWithOptions(%q, %q, %+v) error = %v but CanonicalWithOptions succeeded with %q; want ErrTimezoneUnavailable",
					expression, timezone, options, err, canonical)
			}
			return
		}
		if canonicalErr != nil || canonical != schedule.Canonical() {
			t.Fatalf("CanonicalWithOptions(%q, %q, %+v) = (%q, %v), want %q", expression, timezone, options, canonical, canonicalErr, schedule.Canonical())
		}
		reparsed, err := wallcron.ParseWithOptions(schedule.Expression(), schedule.Timezone(), schedule.Options())
		if err != nil {
			t.Fatalf("re-ParseWithOptions(%q, %q, %+v): %v", schedule.Expression(), schedule.Timezone(), schedule.Options(), err)
		}
		if !schedule.Equal(reparsed) || schedule.Canonical() != reparsed.Canonical() ||
			reparsed.Options() != schedule.Options() || reparsed.String() != schedule.String() {
			t.Fatalf("round trip changed identity: %q vs %q", schedule.Canonical(), reparsed.Canonical())
		}
		data, err := json.Marshal(schedule)
		if err != nil {
			t.Fatalf("Marshal(%q): %v", schedule.Canonical(), err)
		}
		var fromJSON wallcron.Schedule
		if err = json.Unmarshal(data, &fromJSON); err != nil {
			t.Fatalf("Unmarshal(%s): %v", data, err)
		}
		text, err := schedule.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%q): %v", schedule.Canonical(), err)
		}
		var fromText wallcron.Schedule
		if err = fromText.UnmarshalText(text); err != nil {
			t.Fatalf("UnmarshalText(%q): %v", text, err)
		}
		for _, loaded := range []*wallcron.Schedule{&fromJSON, &fromText} {
			if !schedule.Equal(loaded) || loaded.Expression() != schedule.Expression() || loaded.Timezone() != schedule.Timezone() ||
				loaded.Options() != schedule.Options() || loaded.String() != schedule.String() {
				t.Fatalf("serialization round trip changed schedule: %v vs %v", loaded, schedule)
			}
		}
		if (schedule.Fields().Seconds == nil) == schedule.Options().Seconds {
			t.Fatalf("Fields().Seconds = %v for Options %+v, want nil exactly without Seconds",
				schedule.Fields().Seconds, schedule.Options())
		}
		if !schedule.Equal(schedule) { //nolint:gocritic // reflexivity property
			t.Fatalf("Equal is not reflexive for %q", schedule.Canonical())
		}
		if next := schedule.Next(anchor); !next.IsZero() && !next.After(anchor) {
			t.Fatalf("Next(%q, %q) = %s, want strictly after %s or zero", expression, timezone, next, anchor)
		}
		if prev := schedule.Prev(anchor); !prev.IsZero() && (!prev.Before(anchor) || (!schedule.Matches(prev) || !schedule.Matches(prev.In(schedule.Location())))) {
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
			if want.IsZero() || !occurrence.Equal(want) || !occurrence.After(cursor) || (!schedule.Matches(occurrence) || !schedule.Matches(occurrence.In(schedule.Location()))) {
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
				!occurrence.After(cursor) || (!schedule.Matches(occurrence) || !schedule.Matches(occurrence.In(schedule.Location()))) {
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
		other, err := wallcron.ParseWithOptions(otherExpression, otherTimezone, options)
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

// FuzzUnmarshalSchedule properties: arbitrary bytes fed to
// UnmarshalJSON and UnmarshalText never panic; a failure wraps
// exactly one sentinel and leaves the receiver unchanged; a success
// round-trips through both serialized forms to an Equal schedule.
func FuzzUnmarshalSchedule(f *testing.F) {
	seeds := []string{
		`{"expression":"30 9 * * MON-FRI","timezone":"Asia/Kolkata"}`,
		"30 9 * * MON-FRI @ Asia/Kolkata",
		`{"expression":"@daily","timezone":" "}`,
		"@daily @ ",
		`{"expression":"@daily","expression":"@hourly","timezone":"UTC"}`,
		"null",
		"",
		"@daily @ Mars/Olympus",
		"30 2 * * * @ America/New_York fold=second gap=shift-forward",
		`{"expression":"30 2 * * *","timezone":"America/New_York","fold":"both","gap":"shift-backward"}`,
		`{"expression":"60 * * * *","timezone":"UTC"} trailing`,
		`{"expression":"@daily","timezone":"UTC"`,
	}
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	valid, err := wallcron.Parse("30 9 * * MON-FRI", "Asia/Kolkata")
	if err != nil {
		f.Fatalf("Parse seed schedule: %v", err)
	}
	sentinels := []error{
		wallcron.ErrInvalidExpression,
		wallcron.ErrInvalidTimezone,
		wallcron.ErrTimezoneUnavailable,
		wallcron.ErrNoOccurrence,
		wallcron.ErrInvalidSchedule,
		wallcron.ErrInvalidOptions,
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, tc := range []struct {
			name string
			load func(*wallcron.Schedule) error
		}{
			{"json", func(s *wallcron.Schedule) error { return s.UnmarshalJSON(data) }},
			{"text", func(s *wallcron.Schedule) error { return s.UnmarshalText(data) }},
		} {
			anchor := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
			wantNextN := valid.NextN(anchor, 10)
			loaded := *valid
			err := tc.load(&loaded)
			if err != nil {
				wrapped := 0
				for _, sentinel := range sentinels {
					if errors.Is(err, sentinel) {
						wrapped++
					}
				}
				if wrapped != 1 {
					t.Fatalf("%s load(%q) error = %v, wraps %d sentinels, want exactly one", tc.name, data, err, wrapped)
				}
				if loaded.Expression() != valid.Expression() || loaded.Timezone() != valid.Timezone() ||
					loaded.String() != valid.String() || loaded.Canonical() != valid.Canonical() ||
					loaded.Location() != valid.Location() ||
					!slices.EqualFunc(loaded.NextN(anchor, 10), wantNextN, time.Time.Equal) {
					t.Fatalf("failed %s load(%q) changed receiver to %v, want %v", tc.name, data, &loaded, valid)
				}
				continue
			}
			// A JSON success must be structurally valid JSON, so
			// lax acceptance (truncated, trailing) cannot pass.
			if tc.name == "json" && !json.Valid(data) {
				t.Fatalf("json load(%q) succeeded on invalid JSON", data)
			}
			// A success round-trips through both serialized forms.
			encoded, err := json.Marshal(&loaded)
			if err != nil {
				t.Fatalf("Marshal loaded %v: %v", &loaded, err)
			}
			var fromJSON wallcron.Schedule
			if err = json.Unmarshal(encoded, &fromJSON); err != nil {
				t.Fatalf("Unmarshal(%s): %v", encoded, err)
			}
			text, err := loaded.MarshalText()
			if err != nil {
				t.Fatalf("MarshalText loaded %v: %v", &loaded, err)
			}
			var fromText wallcron.Schedule
			if err = fromText.UnmarshalText(text); err != nil {
				t.Fatalf("UnmarshalText(%q): %v", text, err)
			}
			for _, roundTrip := range []*wallcron.Schedule{&fromJSON, &fromText} {
				if !loaded.Equal(roundTrip) || roundTrip.Expression() != loaded.Expression() || roundTrip.Timezone() != loaded.Timezone() ||
					roundTrip.Options() != loaded.Options() || roundTrip.String() != loaded.String() {
					t.Fatalf("loaded %v does not round-trip, want %v", &loaded, roundTrip)
				}
			}
		}
	})
}
