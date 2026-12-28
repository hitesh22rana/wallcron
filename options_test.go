package wallcron_test

import (
	"errors"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

func mustParseOptions(t *testing.T, expression, timezone string, options wallcron.Options) *wallcron.Schedule {
	t.Helper()
	schedule, err := wallcron.ParseWithOptions(expression, timezone, options)
	if err != nil {
		t.Fatalf("ParseWithOptions(%q, %q, %+v): %v", expression, timezone, options, err)
	}
	return schedule
}

func utc(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
}

// America/New_York falls back on 2026-11-01: 01:30 occurs at 05:30Z
// (EDT) and 06:30Z (EST). It springs forward on 2026-03-08: 02:30
// does not exist, the gap is 02:00 EST to 03:00 EDT.
func TestFoldPolicies(t *testing.T) {
	anchor := utc(2026, time.November, 1, 0, 0)
	cases := []struct {
		name       string
		expression string
		fold       wallcron.FoldPolicy
		wantNext   time.Time
	}{
		{"default fixed first", "30 1 * * *", wallcron.FoldDefault, utc(2026, time.November, 1, 5, 30)},
		{"explicit first fixed", "30 1 * * *", wallcron.FoldFirst, utc(2026, time.November, 1, 5, 30)},
		{"second fixed", "30 1 * * *", wallcron.FoldSecond, utc(2026, time.November, 1, 6, 30)},
		{"both fixed first is next", "30 1 * * *", wallcron.FoldBoth, utc(2026, time.November, 1, 5, 30)},
		{"default star both", "*/30 1 * * *", wallcron.FoldDefault, utc(2026, time.November, 1, 5, 0)},
		{"first star", "*/30 1 * * *", wallcron.FoldFirst, utc(2026, time.November, 1, 5, 0)},
		{"second star", "*/30 1 * * *", wallcron.FoldSecond, utc(2026, time.November, 1, 6, 0)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schedule := mustParseOptions(t, tc.expression, "America/New_York", wallcron.Options{Fold: tc.fold})
			if got := schedule.Next(anchor); !got.Equal(tc.wantNext) {
				t.Errorf("Next = %v, want %v", got, tc.wantNext)
			}
			if got := schedule.Options().Fold; got != tc.fold {
				t.Errorf("Options().Fold = %v, want %v", got, tc.fold)
			}
		})
	}

	// Inside the repeated hour the policies diverge.
	inside := utc(2026, time.November, 1, 5, 45) // 01:45 EDT, first pass.
	both := mustParseOptions(t, "30 1 * * *", "America/New_York", wallcron.Options{Fold: wallcron.FoldBoth})
	if got, want := both.Next(inside), utc(2026, time.November, 1, 6, 30); !got.Equal(want) {
		t.Errorf("FoldBoth Next inside fold = %v, want %v", got, want)
	}
	firstStar := mustParseOptions(t, "*/30 1 * * *", "America/New_York", wallcron.Options{Fold: wallcron.FoldFirst})
	if got, want := firstStar.Next(inside), utc(2026, time.November, 2, 6, 0); !got.Equal(want) {
		t.Errorf("FoldFirst star Next inside fold = %v, want %v (next day)", got, want)
	}
	second := mustParseOptions(t, "30 1 * * *", "America/New_York", wallcron.Options{Fold: wallcron.FoldSecond})
	if got, want := second.Prev(utc(2026, time.November, 2, 0, 0)), utc(2026, time.November, 1, 6, 30); !got.Equal(want) {
		t.Errorf("FoldSecond Prev = %v, want %v", got, want)
	}
	if second.Matches(utc(2026, time.November, 1, 5, 30)) {
		t.Error("FoldSecond Matches first instant, want false")
	}
	if !second.Matches(utc(2026, time.November, 1, 6, 30)) {
		t.Error("FoldSecond does not match second instant, want true")
	}
	// An unambiguous day is unaffected by FoldSecond.
	if got, want := second.Next(utc(2026, time.November, 2, 0, 0)), utc(2026, time.November, 2, 6, 30); !got.Equal(want) {
		t.Errorf("FoldSecond Next on plain day = %v, want %v", got, want)
	}
	// NextN walks both instants under FoldBoth, then the next day.
	got := both.NextN(anchor, 3)
	want := []time.Time{
		utc(2026, time.November, 1, 5, 30),
		utc(2026, time.November, 1, 6, 30),
		utc(2026, time.November, 2, 6, 30),
	}
	if len(got) != len(want) {
		t.Fatalf("FoldBoth NextN = %v, want %v", got, want)
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Errorf("FoldBoth NextN[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestGapPolicies(t *testing.T) {
	anchor := utc(2026, time.March, 7, 12, 0)
	cases := []struct {
		name     string
		gap      wallcron.GapPolicy
		wantNext time.Time
		wantPrev time.Time // last occurrence before 2026-03-09T00:00Z
	}{
		{"skip", wallcron.GapSkip, utc(2026, time.March, 9, 6, 30), utc(2026, time.March, 7, 7, 30)},
		{"shift forward", wallcron.GapShiftForward, utc(2026, time.March, 8, 7, 30), utc(2026, time.March, 8, 7, 30)},
		{"shift backward", wallcron.GapShiftBackward, utc(2026, time.March, 8, 6, 30), utc(2026, time.March, 8, 6, 30)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schedule := mustParseOptions(t, "30 2 * * *", "America/New_York", wallcron.Options{Gap: tc.gap})
			if got := schedule.Next(anchor); !got.Equal(tc.wantNext) {
				t.Errorf("Next = %v, want %v", got, tc.wantNext)
			}
			if got := schedule.Prev(utc(2026, time.March, 9, 0, 0)); !got.Equal(tc.wantPrev) {
				t.Errorf("Prev = %v, want %v", got, tc.wantPrev)
			}
		})
	}

	forward := mustParseOptions(t, "30 2 * * *", "America/New_York", wallcron.Options{Gap: wallcron.GapShiftForward})
	if !forward.Matches(utc(2026, time.March, 8, 7, 30)) {
		t.Error("GapShiftForward does not match 03:30 EDT, want true")
	}
	if forward.Matches(utc(2026, time.March, 8, 6, 30)) {
		t.Error("GapShiftForward matches 01:30 EST, want false")
	}
	// A plain day still matches at the scheduled wall time.
	if !forward.Matches(utc(2026, time.March, 9, 6, 30)) {
		t.Error("GapShiftForward does not match plain-day 02:30 EDT, want true")
	}
	backward := mustParseOptions(t, "30 2 * * *", "America/New_York", wallcron.Options{Gap: wallcron.GapShiftBackward})
	if !backward.Matches(utc(2026, time.March, 8, 6, 30)) {
		t.Error("GapShiftBackward does not match 01:30 EST, want true")
	}
	if backward.Matches(utc(2026, time.March, 8, 7, 30)) {
		t.Error("GapShiftBackward matches 03:30 EDT, want false")
	}

	// A shifted occurrence colliding with a scheduled wall time is
	// one occurrence, not two.
	collide := mustParseOptions(t, "30 2,3 * * *", "America/New_York", wallcron.Options{Gap: wallcron.GapShiftForward})
	got := collide.NextN(utc(2026, time.March, 8, 0, 0), 2)
	want := []time.Time{utc(2026, time.March, 8, 7, 30), utc(2026, time.March, 9, 6, 30)}
	if len(got) != len(want) || !got[0].Equal(want[0]) || !got[1].Equal(want[1]) {
		t.Errorf("colliding NextN = %v, want %v", got, want)
	}
}

// Matches depends only on the instant, never on the location the
// caller attached to it. The gap-shift path derives candidate wall
// times from segment offsets, so a non-UTC representation must not
// add the caller's offset a second time.
func TestGapShiftMatchesLocationIndependent(t *testing.T) {
	locations := []*time.Location{
		time.UTC,
		time.FixedZone("plus0530", 5*3600+30*60),
		time.FixedZone("odd", 3600+2*60+3),
	}
	cases := []struct {
		name    string
		gap     wallcron.GapPolicy
		instant time.Time
		want    bool
	}{
		{"forward shifted", wallcron.GapShiftForward, utc(2026, time.March, 8, 7, 30), true},
		{"forward plain day", wallcron.GapShiftForward, utc(2026, time.March, 9, 6, 30), true},
		{"forward ordinary non-occurrence", wallcron.GapShiftForward, utc(2026, time.March, 9, 10, 30), false},
		{"backward shifted", wallcron.GapShiftBackward, utc(2026, time.March, 8, 6, 30), true},
		{"backward plain day", wallcron.GapShiftBackward, utc(2026, time.March, 9, 6, 30), true},
		{"backward ordinary non-occurrence", wallcron.GapShiftBackward, utc(2026, time.March, 9, 10, 30), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schedule := mustParseOptions(t, "30 2 * * *", "America/New_York", wallcron.Options{Gap: tc.gap})
			representations := append([]*time.Location{schedule.Location()}, locations...)
			for _, location := range representations {
				instant := tc.instant.In(location)
				if got := schedule.Matches(instant); got != tc.want {
					t.Errorf("Matches(%v) = %v, want %v", instant, got, tc.want)
				}
			}
		})
	}

	// UTC schedules compare equal across policies, so their Matches
	// results must agree in every representation too.
	plain := mustParseOptions(t, "@daily", "UTC", wallcron.Options{})
	shifted := mustParseOptions(t, "@daily", "UTC", wallcron.Options{Gap: wallcron.GapShiftForward})
	if !plain.Equal(shifted) {
		t.Fatal("UTC @daily schedules with different gap policies are not Equal")
	}
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	for _, instant := range []time.Time{utc(2026, time.March, 9, 0, 0), utc(2026, time.March, 9, 4, 0)} {
		local := instant.In(newYork)
		if plain.Matches(local) != shifted.Matches(local) {
			t.Errorf("Equal UTC schedules disagree on Matches(%v): plain %v, shifted %v",
				local, plain.Matches(local), shifted.Matches(local))
		}
	}
}

func TestGapPolicySkippedDayAndSubHour(t *testing.T) {
	// Pacific/Apia skipped 2011-12-30 entirely (-10:00 to +14:00).
	forward := mustParseOptions(t, "0 9 30 12 *", "Pacific/Apia", wallcron.Options{Gap: wallcron.GapShiftForward})
	if got, want := forward.Next(utc(2011, time.December, 28, 0, 0)), utc(2011, time.December, 30, 19, 0); !got.Equal(want) {
		t.Errorf("Apia shift-forward Next = %v, want %v (2011-12-31 09:00 +14:00)", got, want)
	}
	if !forward.Matches(utc(2011, time.December, 30, 19, 0)) {
		t.Error("Apia shift-forward does not match shifted instant")
	}
	backward := mustParseOptions(t, "0 9 30 12 *", "Pacific/Apia", wallcron.Options{Gap: wallcron.GapShiftBackward})
	if got, want := backward.Next(utc(2011, time.December, 28, 0, 0)), utc(2011, time.December, 29, 19, 0); !got.Equal(want) {
		t.Errorf("Apia shift-backward Next = %v, want %v (2011-12-29 09:00 -10:00)", got, want)
	}
	if got, want := forward.Prev(utc(2012, time.January, 2, 0, 0)), utc(2011, time.December, 30, 19, 0); !got.Equal(want) {
		t.Errorf("Apia shift-forward Prev = %v, want %v", got, want)
	}
	if forward.Matches(utc(2012, time.January, 15, 0, 0)) {
		t.Error("Apia shift-forward matches an unrelated January instant")
	}

	// Australia/Lord_Howe springs forward 30 minutes on 2026-10-04:
	// 02:00 +10:30 becomes 02:30 +11:00, so 02:15 is in the gap.
	lordForward := mustParseOptions(t, "15 2 * * *", "Australia/Lord_Howe", wallcron.Options{Gap: wallcron.GapShiftForward})
	if got, want := lordForward.Next(utc(2026, time.October, 3, 0, 0)), utc(2026, time.October, 3, 15, 45); !got.Equal(want) {
		t.Errorf("Lord Howe shift-forward Next = %v, want %v (02:45 +11:00)", got, want)
	}
	lordBackward := mustParseOptions(t, "15 2 * * *", "Australia/Lord_Howe", wallcron.Options{Gap: wallcron.GapShiftBackward})
	if got, want := lordBackward.Next(utc(2026, time.October, 3, 0, 0)), utc(2026, time.October, 3, 15, 15); !got.Equal(want) {
		t.Errorf("Lord Howe shift-backward Next = %v, want %v (01:45 +10:30)", got, want)
	}
}

func TestGapShiftRescuesAllGapSchedule(t *testing.T) {
	// Every first Sunday of October in Australia/Sydney springs
	// forward 02:00 to 03:00, so hour 2 on that Sunday is always a
	// gap under GapSkip.
	skip := mustParseOptions(t, "* 2 1-7 10 */7", "Australia/Sydney", wallcron.Options{})
	if err := skip.ValidateAt(utc(2026, time.January, 1, 0, 0)); !errors.Is(err, wallcron.ErrNoOccurrence) {
		t.Errorf("all-gap GapSkip ValidateAt error = %v, want ErrNoOccurrence", err)
	}
	forward := mustParseOptions(t, "* 2 1-7 10 */7", "Australia/Sydney", wallcron.Options{Gap: wallcron.GapShiftForward})
	// 2026-10-04 02:00 shifted to 03:00 AEDT (+11:00).
	if got, want := forward.Next(utc(2026, time.October, 1, 0, 0)), utc(2026, time.October, 3, 16, 0); !got.Equal(want) {
		t.Errorf("all-gap shift-forward Next = %v, want %v", got, want)
	}
	if err := forward.ValidateAt(utc(2026, time.January, 1, 0, 0)); err != nil {
		t.Errorf("all-gap shift-forward ValidateAt = %v, want nil", err)
	}
}

func TestOptionsCanonicalIdentity(t *testing.T) {
	def := mustParseOptions(t, "30 1 * * *", "America/New_York", wallcron.Options{})
	plain, err := wallcron.Parse("30 1 * * *", "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if !def.Equal(plain) || def.Canonical() != plain.Canonical() {
		t.Error("zero Options differs from Parse")
	}
	// Policies that fire like the default share its identity.
	explicitFirst := mustParseOptions(t, "30 1 * * *", "America/New_York", wallcron.Options{Fold: wallcron.FoldFirst})
	if !explicitFirst.Equal(def) {
		t.Error("explicit FoldFirst on fixed fields differs from default")
	}
	starDefault := mustParseOptions(t, "*/30 1 * * *", "America/New_York", wallcron.Options{})
	starBoth := mustParseOptions(t, "*/30 1 * * *", "America/New_York", wallcron.Options{Fold: wallcron.FoldBoth})
	if !starBoth.Equal(starDefault) {
		t.Error("explicit FoldBoth on star fields differs from default")
	}
	// Policies that fire differently compare distinct.
	for _, options := range []wallcron.Options{
		{Fold: wallcron.FoldSecond},
		{Fold: wallcron.FoldBoth},
		{Gap: wallcron.GapShiftForward},
		{Gap: wallcron.GapShiftBackward},
	} {
		other := mustParseOptions(t, "30 1 * * *", "America/New_York", options)
		if other.Equal(def) {
			t.Errorf("options %+v compare equal to default, want distinct", options)
		}
	}
	// In UTC every policy normalizes away.
	utcDefault := mustParseOptions(t, "30 1 * * *", "UTC", wallcron.Options{})
	utcSecond := mustParseOptions(t, "30 1 * * *", "UTC", wallcron.Options{Fold: wallcron.FoldSecond, Gap: wallcron.GapShiftForward})
	if !utcSecond.Equal(utcDefault) {
		t.Error("UTC policy schedule differs from UTC default")
	}
	// Calendar-impossible collapse ignores policies.
	neverA := mustParseOptions(t, "0 0 30 2 *", "America/New_York", wallcron.Options{Fold: wallcron.FoldSecond, Gap: wallcron.GapShiftForward})
	neverB := mustParseOptions(t, "0 0 31 4 *", "America/New_York", wallcron.Options{})
	if !neverA.Equal(neverB) {
		t.Error("calendar-impossible schedules with different policies differ")
	}
	// Package-level CanonicalWithOptions agrees with the method and
	// consults the catalog only.
	canonical, err := wallcron.CanonicalWithOptions("30 1 * * *", "America/New_York", wallcron.Options{Fold: wallcron.FoldSecond})
	if err != nil {
		t.Fatal(err)
	}
	second := mustParseOptions(t, "30 1 * * *", "America/New_York", wallcron.Options{Fold: wallcron.FoldSecond})
	if canonical != second.Canonical() {
		t.Errorf("CanonicalWithOptions = %q, want %q", canonical, second.Canonical())
	}
}

func TestOptionsValidation(t *testing.T) {
	for _, options := range []wallcron.Options{
		{Fold: wallcron.FoldPolicy(-1)},
		{Fold: wallcron.FoldPolicy(4)},
		{Gap: wallcron.GapPolicy(-1)},
		{Gap: wallcron.GapPolicy(3)},
	} {
		if _, err := wallcron.ParseWithOptions("30 1 * * *", "UTC", options); !errors.Is(err, wallcron.ErrInvalidOptions) {
			t.Errorf("ParseWithOptions(%+v) error = %v, want ErrInvalidOptions", options, err)
		}
		if _, err := wallcron.CanonicalWithOptions("30 1 * * *", "UTC", options); !errors.Is(err, wallcron.ErrInvalidOptions) {
			t.Errorf("CanonicalWithOptions(%+v) error = %v, want ErrInvalidOptions", options, err)
		}
		if _, err := wallcron.NextAfterWithOptions("30 1 * * *", "UTC", options, utc(2026, time.January, 1, 0, 0)); !errors.Is(err, wallcron.ErrInvalidOptions) {
			t.Errorf("NextAfterWithOptions(%+v) error = %v, want ErrInvalidOptions", options, err)
		}
		if _, err := wallcron.PrevBeforeWithOptions("30 1 * * *", "UTC", options, utc(2026, time.January, 1, 0, 0)); !errors.Is(err, wallcron.ErrInvalidOptions) {
			t.Errorf("PrevBeforeWithOptions(%+v) error = %v, want ErrInvalidOptions", options, err)
		}
	}
	// Exactly one sentinel, and options are checked before the
	// expression and timezone.
	_, err := wallcron.ParseWithOptions("not a cron", "Mars/Olympus", wallcron.Options{Fold: wallcron.FoldPolicy(9)})
	if !errors.Is(err, wallcron.ErrInvalidOptions) || errors.Is(err, wallcron.ErrInvalidExpression) || errors.Is(err, wallcron.ErrInvalidTimezone) {
		t.Errorf("invalid options with invalid expression/timezone error = %v, want only ErrInvalidOptions", err)
	}
	// Policy names.
	names := []struct {
		got  string
		want string
	}{
		{wallcron.FoldDefault.String(), "default"},
		{wallcron.FoldFirst.String(), "first"},
		{wallcron.FoldSecond.String(), "second"},
		{wallcron.FoldBoth.String(), "both"},
		{wallcron.FoldPolicy(9).String(), "FoldPolicy(9)"},
		{wallcron.GapSkip.String(), "skip"},
		{wallcron.GapShiftForward.String(), "shift-forward"},
		{wallcron.GapShiftBackward.String(), "shift-backward"},
		{wallcron.GapPolicy(-2).String(), "GapPolicy(-2)"},
	}
	for _, tc := range names {
		if tc.got != tc.want {
			t.Errorf("policy String = %q, want %q", tc.got, tc.want)
		}
	}
}

func TestOptionsPackageHelpers(t *testing.T) {
	next, err := wallcron.NextAfterWithOptions("30 2 * * *", "America/New_York",
		wallcron.Options{Gap: wallcron.GapShiftForward}, utc(2026, time.March, 7, 12, 0))
	if err != nil {
		t.Fatal(err)
	}
	if want := utc(2026, time.March, 8, 7, 30); !next.Equal(want) {
		t.Errorf("NextAfterWithOptions = %v, want %v", next, want)
	}
	prev, err := wallcron.PrevBeforeWithOptions("30 1 * * *", "America/New_York",
		wallcron.Options{Fold: wallcron.FoldSecond}, utc(2026, time.November, 2, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if want := utc(2026, time.November, 1, 6, 30); !prev.Equal(want) {
		t.Errorf("PrevBeforeWithOptions = %v, want %v", prev, want)
	}
	if _, err := wallcron.NextAfterWithOptions("0 0 30 2 *", "UTC",
		wallcron.Options{Gap: wallcron.GapShiftForward}, utc(2026, time.January, 1, 0, 0)); !errors.Is(err, wallcron.ErrNoOccurrence) {
		t.Errorf("NextAfterWithOptions impossible error = %v, want ErrNoOccurrence", err)
	}
	if _, err := wallcron.PrevBeforeWithOptions("0 0 30 2 *", "UTC",
		wallcron.Options{}, utc(2026, time.January, 1, 0, 0)); !errors.Is(err, wallcron.ErrNoOccurrence) {
		t.Errorf("PrevBeforeWithOptions impossible error = %v, want ErrNoOccurrence", err)
	}
}

func TestOptionsSerializationRoundTrip(t *testing.T) {
	options := wallcron.Options{Fold: wallcron.FoldSecond, Gap: wallcron.GapShiftForward}
	schedule := mustParseOptions(t, "30 2 * * *", "America/New_York", options)

	jsonBytes, err := schedule.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := `{"expression":"30 2 * * *","timezone":"America/New_York","fold":"second","gap":"shift-forward"}`
	if string(jsonBytes) != wantJSON {
		t.Errorf("MarshalJSON = %s, want %s", jsonBytes, wantJSON)
	}
	var fromJSON wallcron.Schedule
	if err = fromJSON.UnmarshalJSON(jsonBytes); err != nil {
		t.Fatal(err)
	}
	if !fromJSON.Equal(schedule) || fromJSON.Options() != options {
		t.Errorf("JSON round trip = %v %+v, want %v %+v", fromJSON.String(), fromJSON.Options(), schedule.String(), options)
	}

	text, err := schedule.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	wantText := "30 2 * * * @ America/New_York fold=second gap=shift-forward"
	if string(text) != wantText || schedule.String() != wantText {
		t.Errorf("MarshalText = %q, String = %q, want %q", text, schedule.String(), wantText)
	}
	var fromText wallcron.Schedule
	if err = fromText.UnmarshalText(text); err != nil {
		t.Fatal(err)
	}
	if !fromText.Equal(schedule) || fromText.Options() != options {
		t.Errorf("text round trip = %v %+v, want %v %+v", fromText.String(), fromText.Options(), schedule.String(), options)
	}
	// Suffix order does not matter on load.
	var reordered wallcron.Schedule
	if err = reordered.UnmarshalText([]byte("30 2 * * * @ America/New_York gap=shift-forward fold=second")); err != nil {
		t.Fatal(err)
	}
	if !reordered.Equal(schedule) {
		t.Error("reordered suffixes load to a different schedule")
	}

	// A default schedule keeps the plain form, byte for byte.
	def := mustParseOptions(t, "30 2 * * *", "America/New_York", wallcron.Options{})
	defJSON, err := def.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"expression":"30 2 * * *","timezone":"America/New_York"}`; string(defJSON) != want {
		t.Errorf("default MarshalJSON = %s, want %s", defJSON, want)
	}
	if def.String() != "30 2 * * * @ America/New_York" {
		t.Errorf("default String = %q", def.String())
	}
}

func TestOptionsSerializationStrict(t *testing.T) {
	jsonCases := []string{
		`{"expression":"30 2 * * *","timezone":"UTC","fold":"third"}`,
		`{"expression":"30 2 * * *","timezone":"UTC","gap":"shift"}`,
		`{"expression":"30 2 * * *","timezone":"UTC","fold":"first","fold":"second"}`,
		`{"expression":"30 2 * * *","timezone":"UTC","gap":"skip","gap":"shift-forward"}`,
		`{"expression":"30 2 * * *","timezone":"UTC","gap":1}`,
		`{"expression":"30 2 * * *","timezone":"UTC","Fold":"first"}`,
	}
	for _, input := range jsonCases {
		var schedule wallcron.Schedule
		if err := schedule.UnmarshalJSON([]byte(input)); !errors.Is(err, wallcron.ErrInvalidSchedule) {
			t.Errorf("UnmarshalJSON(%s) error = %v, want ErrInvalidSchedule", input, err)
		}
	}
	textCases := []string{
		"30 2 * * * @ UTC fold=third",
		"30 2 * * * @ UTC gap=shift",
		"30 2 * * * @ UTC fold=first fold=second",
		"30 2 * * * @ UTC gap=skip gap=shift-forward",
		"30 2 * * * @ UTC extra",
		"30 2 * * * @ UTC mode=first",
		"30 2 * * * @ UTC fold",
		"30 2 * * * @",
	}
	for _, input := range textCases {
		var schedule wallcron.Schedule
		if err := schedule.UnmarshalText([]byte(input)); !errors.Is(err, wallcron.ErrInvalidSchedule) {
			t.Errorf("UnmarshalText(%q) error = %v, want ErrInvalidSchedule", input, err)
		}
	}
	// Explicit default policy names in JSON load as the zero Options.
	var jsonDefault wallcron.Schedule
	if err := jsonDefault.UnmarshalJSON([]byte(`{"expression":"30 2 * * *","timezone":"UTC","fold":"default","gap":"skip"}`)); err != nil {
		t.Fatal(err)
	}
	if jsonDefault.Options() != (wallcron.Options{}) {
		t.Errorf("JSON explicit defaults Options = %+v, want zero", jsonDefault.Options())
	}
	// Every policy name loads.
	var both wallcron.Schedule
	if err := both.UnmarshalText([]byte("30 2 * * * @ UTC fold=both gap=shift-backward")); err != nil {
		t.Fatal(err)
	}
	if want := (wallcron.Options{Fold: wallcron.FoldBoth, Gap: wallcron.GapShiftBackward}); both.Options() != want {
		t.Errorf("fold=both gap=shift-backward Options = %+v, want %+v", both.Options(), want)
	}
	// Explicit default policy names load and report as supplied.
	var schedule wallcron.Schedule
	if err := schedule.UnmarshalText([]byte("30 2 * * * @ UTC fold=default gap=skip")); err != nil {
		t.Fatal(err)
	}
	if schedule.Options() != (wallcron.Options{}) {
		t.Errorf("explicit defaults Options = %+v, want zero", schedule.Options())
	}
}

func TestOptionsLandingDateAnchors(t *testing.T) {
	// Apia shift-forward anchored on the landing date: the scheduled
	// wall date (2011-12-30, skipped) is the day before the anchor's
	// local date (2011-12-31), and the shifted occurrence is still
	// ahead.
	forward := mustParseOptions(t, "0 9 30 12 *", "Pacific/Apia", wallcron.Options{Gap: wallcron.GapShiftForward})
	if got, want := forward.Next(utc(2011, time.December, 30, 10, 0)), utc(2011, time.December, 30, 19, 0); !got.Equal(want) {
		t.Errorf("Apia shift-forward Next from landing date = %v, want %v", got, want)
	}
	// Apia shift-backward Matches at the landing instant, whose
	// scheduled wall date is the day after its local date.
	backward := mustParseOptions(t, "0 9 30 12 *", "Pacific/Apia", wallcron.Options{Gap: wallcron.GapShiftBackward})
	if !backward.Matches(utc(2011, time.December, 29, 19, 0)) {
		t.Error("Apia shift-backward does not match landing instant 2011-12-29T19:00Z")
	}
	// Goose Bay falls back across midnight on 2010-11-07 (00:01 ADT
	// to 23:01 AST on 2010-11-06), so the second 23:30 belongs to the
	// previous wall date relative to an anchor at 00:00 first-fold.
	second := mustParseOptions(t, "30 23 * * *", "America/Goose_Bay", wallcron.Options{Fold: wallcron.FoldSecond})
	if got, want := second.Next(utc(2010, time.November, 7, 3, 0)), utc(2010, time.November, 7, 3, 30); !got.Equal(want) {
		t.Errorf("Goose Bay FoldSecond Next from next date = %v, want %v", got, want)
	}
}

func TestOptionsExactCanonicalTokens(t *testing.T) {
	const prefix = "wc1:30 1 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31:star " +
		"1,2,3,4,5,6,7,8,9,10,11,12 0,1,2,3,4,5,6:star "
	cases := []struct {
		options wallcron.Options
		want    string
	}{
		{wallcron.Options{}, prefix + "first-fold @ America/New_York"},
		{wallcron.Options{Fold: wallcron.FoldSecond}, prefix + "second-fold @ America/New_York"},
		{wallcron.Options{Fold: wallcron.FoldBoth}, prefix + "both-folds @ America/New_York"},
		{wallcron.Options{Gap: wallcron.GapShiftForward}, prefix + "first-fold gap-shift-forward @ America/New_York"},
		{wallcron.Options{Gap: wallcron.GapShiftBackward}, prefix + "first-fold gap-shift-backward @ America/New_York"},
	}
	seen := make(map[string]wallcron.Options)
	for _, tc := range cases {
		schedule := mustParseOptions(t, "30 1 * * *", "America/New_York", tc.options)
		if got := schedule.Canonical(); got != tc.want {
			t.Errorf("Canonical(%+v) = %q, want %q", tc.options, got, tc.want)
		}
		if other, dup := seen[tc.want]; dup {
			t.Errorf("canonical %q shared by %+v and %+v", tc.want, other, tc.options)
		}
		seen[tc.want] = tc.options
	}
}

func TestOptionsBetweenAndHistoricalShift(t *testing.T) {
	both := mustParseOptions(t, "30 1 * * *", "America/New_York", wallcron.Options{Fold: wallcron.FoldBoth})
	var got []time.Time
	for instant := range both.Between(utc(2026, time.November, 1, 0, 0), utc(2026, time.November, 2, 0, 0)) {
		got = append(got, instant)
	}
	want := []time.Time{utc(2026, time.November, 1, 5, 30), utc(2026, time.November, 1, 6, 30)}
	if len(got) != len(want) || !got[0].Equal(want[0]) || !got[1].Equal(want[1]) {
		t.Errorf("FoldBoth Between = %v, want %v", got, want)
	}
	forward := mustParseOptions(t, "30 2 * * *", "America/New_York", wallcron.Options{Gap: wallcron.GapShiftForward})
	got = got[:0]
	for instant := range forward.Between(utc(2026, time.March, 8, 0, 0), utc(2026, time.March, 9, 0, 0)) {
		got = append(got, instant)
	}
	if len(got) != 1 || !got[0].Equal(utc(2026, time.March, 8, 7, 30)) {
		t.Errorf("GapShiftForward Between = %v, want [2026-03-08T07:30Z]", got)
	}
	// A shifted instant need not align to the local minute when the
	// gap length is not a whole number of minutes: Africa/Abidjan
	// jumped 16m08s at the start of 1912, so midnight shifted forward
	// lands at 00:16:08 local time.
	historical := mustParseOptions(t, "0 0 1 1 *", "Africa/Abidjan", wallcron.Options{Gap: wallcron.GapShiftForward})
	shifted := time.Date(1912, time.January, 1, 0, 16, 8, 0, time.UTC)
	if !historical.Matches(shifted) {
		t.Errorf("historical shift-forward does not match %v", shifted)
	}
	if got := historical.Next(utc(1911, time.December, 31, 0, 0)); !got.Equal(shifted) {
		t.Errorf("historical shift-forward Next = %v, want %v", got, shifted)
	}
	// An instant with nonzero seconds matches nothing under a shift
	// policy in a whole-minute-offset zone.
	if forward.Matches(time.Date(2026, time.March, 8, 7, 30, 30, 0, time.UTC)) {
		t.Error("GapShiftForward matches an instant with 30 seconds")
	}
}

func TestOptionsCombinedFoldAndGap(t *testing.T) {
	schedule := mustParseOptions(t, "30 1,2 * * *", "America/New_York",
		wallcron.Options{Fold: wallcron.FoldSecond, Gap: wallcron.GapShiftForward})
	// March gap: 02:30 does not exist and shifts to 03:30 EDT.
	if got, want := schedule.Next(utc(2026, time.March, 8, 6, 45)), utc(2026, time.March, 8, 7, 30); !got.Equal(want) {
		t.Errorf("combined Next across gap = %v, want %v", got, want)
	}
	if !schedule.Matches(utc(2026, time.March, 8, 7, 30)) {
		t.Error("combined does not match shifted gap instant")
	}
	// November fold: 01:30 occurs twice, only the second matches.
	if got, want := schedule.Next(utc(2026, time.November, 1, 5, 0)), utc(2026, time.November, 1, 6, 30); !got.Equal(want) {
		t.Errorf("combined Next across fold = %v, want %v", got, want)
	}
	if schedule.Matches(utc(2026, time.November, 1, 5, 30)) {
		t.Error("combined matches first fold instant, want false")
	}
	if !schedule.Matches(utc(2026, time.November, 1, 6, 30)) {
		t.Error("combined does not match second fold instant")
	}
	if got, want := schedule.Prev(utc(2026, time.November, 1, 7, 0)), utc(2026, time.November, 1, 6, 30); !got.Equal(want) {
		t.Errorf("combined Prev across fold = %v, want %v", got, want)
	}
}

func TestFoldSecondGapSkipAcrossGap(t *testing.T) {
	// FoldSecond with GapSkip still skips the spring-forward gap day.
	schedule := mustParseOptions(t, "30 2 * * *", "America/New_York", wallcron.Options{Fold: wallcron.FoldSecond})
	if got, want := schedule.Next(utc(2026, time.March, 7, 12, 0)), utc(2026, time.March, 9, 6, 30); !got.Equal(want) {
		t.Errorf("FoldSecond GapSkip Next across gap = %v, want %v", got, want)
	}
	if got, want := schedule.Prev(utc(2026, time.March, 9, 0, 0)), utc(2026, time.March, 7, 7, 30); !got.Equal(want) {
		t.Errorf("FoldSecond GapSkip Prev across gap = %v, want %v", got, want)
	}
}
