package wallcron_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

var secondsOptions = wallcron.Options{Seconds: true}

func mustParseSeconds(t *testing.T, expression, timezone string, options wallcron.Options) *wallcron.Schedule {
	t.Helper()
	options.Seconds = true
	schedule, err := wallcron.ParseWithOptions(expression, timezone, options)
	if err != nil {
		t.Fatalf("ParseWithOptions(%q, %q, %+v): %v", expression, timezone, options, err)
	}
	return schedule
}

func TestFieldsIntrospection(t *testing.T) {
	schedule, err := wallcron.Parse("*/5,0 9-17 * JAN-MAR MON-FRI", "Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	fields := schedule.Fields()
	if fields.Seconds != nil {
		t.Errorf("Seconds = %v, want nil for a five-field schedule", fields.Seconds)
	}
	if fields.SecondStar {
		t.Error("SecondStar = true, want false for a five-field schedule")
	}
	if !slices.Equal(fields.Minutes, []int{0, 5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55}) {
		t.Errorf("Minutes = %v", fields.Minutes)
	}
	if !slices.Equal(fields.Hours, []int{9, 10, 11, 12, 13, 14, 15, 16, 17}) {
		t.Errorf("Hours = %v", fields.Hours)
	}
	if len(fields.DaysOfMonth) != 31 || fields.DaysOfMonth[0] != 1 || fields.DaysOfMonth[30] != 31 {
		t.Errorf("DaysOfMonth = %v", fields.DaysOfMonth)
	}
	if !slices.Equal(fields.Months, []int{1, 2, 3}) {
		t.Errorf("Months = %v", fields.Months)
	}
	if !slices.Equal(fields.DaysOfWeek, []int{1, 2, 3, 4, 5}) {
		t.Errorf("DaysOfWeek = %v", fields.DaysOfWeek)
	}
	if !fields.MinuteStar || fields.HourStar || !fields.DayOfMonthStar || fields.DayOfWeekStar {
		t.Errorf("star bits = %+v, want minute and day-of-month only", fields)
	}
	// Returned slices are copies.
	fields.Minutes[0] = 99
	fields.DaysOfWeek[0] = 99
	again := schedule.Fields()
	if again.Minutes[0] != 0 || again.DaysOfWeek[0] != 1 {
		t.Errorf("mutating returned Fields changed the schedule: %+v", again)
	}
}

func TestFieldsDescriptorAndSundayAlias(t *testing.T) {
	daily, err := wallcron.Parse("@daily", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	fields := daily.Fields()
	if !slices.Equal(fields.Minutes, []int{0}) || !slices.Equal(fields.Hours, []int{0}) ||
		len(fields.DaysOfMonth) != 31 || len(fields.Months) != 12 || len(fields.DaysOfWeek) != 7 {
		t.Errorf("@daily Fields = %+v", fields)
	}
	if fields.MinuteStar || fields.HourStar || !fields.DayOfMonthStar || !fields.DayOfWeekStar {
		t.Errorf("@daily star bits = %+v", fields)
	}
	sunday, err := wallcron.Parse("0 0 * * 7", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if got := sunday.Fields().DaysOfWeek; !slices.Equal(got, []int{0}) {
		t.Errorf("day-of-week 7 Fields = %v, want [0]", got)
	}
}

func TestFieldsSeconds(t *testing.T) {
	schedule := mustParseSeconds(t, "*/20 30 9 * * MON", "UTC", wallcron.Options{})
	fields := schedule.Fields()
	if !slices.Equal(fields.Seconds, []int{0, 20, 40}) {
		t.Errorf("Seconds = %v, want [0 20 40]", fields.Seconds)
	}
	if !fields.SecondStar || fields.MinuteStar || fields.HourStar {
		t.Errorf("star bits = %+v, want second only", fields)
	}
	fields.Seconds[0] = 99
	if got := schedule.Fields().Seconds; got[0] != 0 {
		t.Errorf("mutating returned Seconds changed the schedule: %v", got)
	}
	descriptor := mustParseSeconds(t, "@daily", "UTC", wallcron.Options{})
	if got := descriptor.Fields().Seconds; !slices.Equal(got, []int{0}) {
		t.Errorf("@daily with Seconds Fields().Seconds = %v, want [0]", got)
	}
}

func TestFieldsZeroAndNilPanic(t *testing.T) {
	var zero wallcron.Schedule
	assertPanics(t, func() { zero.Fields() })
	var nilSchedule *wallcron.Schedule
	assertPanics(t, func() { nilSchedule.Fields() })
}

func assertPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("expected panic, got none")
		}
	}()
	fn()
}

func TestSecondsGrammarOptIn(t *testing.T) {
	// Parse and ParseWithOptions without Seconds reject six fields.
	for _, options := range []wallcron.Options{{}, {Fold: wallcron.FoldBoth}} {
		if _, err := wallcron.ParseWithOptions("15 30 9 * * *", "UTC", options); !errors.Is(err, wallcron.ErrInvalidExpression) {
			t.Errorf("ParseWithOptions six-field without Seconds error = %v, want ErrInvalidExpression", err)
		}
	}
	if _, err := wallcron.Parse("15 30 9 * * *", "UTC"); !errors.Is(err, wallcron.ErrInvalidExpression) {
		t.Errorf("Parse six-field error = %v, want ErrInvalidExpression", err)
	}
	// Seconds rejects five fields and seven fields.
	for _, expression := range []string{"30 9 * * *", "0 15 30 9 * * *", "60 30 9 * * *", "-1 30 9 * * *", "? 30 9 * * *"} {
		if _, err := wallcron.ParseWithOptions(expression, "UTC", secondsOptions); !errors.Is(err, wallcron.ErrInvalidExpression) {
			t.Errorf("ParseWithOptions(%q, Seconds) error = %v, want ErrInvalidExpression", expression, err)
		}
	}
	schedule := mustParseSeconds(t, "15 30 9 * * *", "UTC", wallcron.Options{})
	if schedule.Options() != secondsOptions {
		t.Errorf("Options() = %+v, want %+v", schedule.Options(), secondsOptions)
	}
	if schedule.Expression() != "15 30 9 * * *" {
		t.Errorf("Expression() = %q", schedule.Expression())
	}
}

func TestSecondsOccurrences(t *testing.T) {
	schedule := mustParseSeconds(t, "15,45 30 9 * * *", "UTC", wallcron.Options{})
	anchor := time.Date(2026, 12, 28, 9, 30, 15, 0, time.UTC)
	if got, want := schedule.Next(anchor), time.Date(2026, 12, 28, 9, 30, 45, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Next = %s, want %s (strictly after)", got, want)
	}
	if got, want := schedule.Prev(anchor), time.Date(2026, 12, 27, 9, 30, 45, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Prev = %s, want %s (strictly before)", got, want)
	}
	// Fractional anchors: the occurrence at the floored second is
	// before a fractional anchor for Prev and after it for Next only
	// when it is the next whole second.
	fractional := time.Date(2026, 12, 28, 9, 30, 15, 500_000_000, time.UTC)
	if got, want := schedule.Prev(fractional), time.Date(2026, 12, 28, 9, 30, 15, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Prev(fractional) = %s, want %s", got, want)
	}
	if got, want := schedule.Next(fractional), time.Date(2026, 12, 28, 9, 30, 45, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Next(fractional) = %s, want %s", got, want)
	}
	nextN := schedule.NextN(time.Date(2026, 12, 28, 9, 30, 0, 0, time.UTC), 3)
	wantN := []time.Time{
		time.Date(2026, 12, 28, 9, 30, 15, 0, time.UTC),
		time.Date(2026, 12, 28, 9, 30, 45, 0, time.UTC),
		time.Date(2026, 12, 29, 9, 30, 15, 0, time.UTC),
	}
	if !slices.EqualFunc(nextN, wantN, time.Time.Equal) {
		t.Errorf("NextN = %v, want %v", nextN, wantN)
	}
	count := 0
	for occurrence := range schedule.Between(time.Date(2026, 12, 28, 9, 30, 15, 0, time.UTC), time.Date(2026, 12, 29, 9, 30, 15, 0, time.UTC)) {
		if !schedule.Matches(occurrence) {
			t.Errorf("Between yielded non-matching %s", occurrence)
		}
		count++
	}
	if count != 2 {
		t.Errorf("Between count = %d, want 2 (start excluded, end included)", count)
	}
}

func TestSecondsMatches(t *testing.T) {
	schedule := mustParseSeconds(t, "15 30 9 * * *", "America/New_York", wallcron.Options{})
	occurrence := time.Date(2026, 12, 28, 14, 30, 15, 0, time.UTC) // 09:30:15 EST
	if !schedule.Matches(occurrence) {
		t.Errorf("Matches(%s) = false, want true", occurrence)
	}
	if !schedule.Matches(occurrence.In(schedule.Location())) {
		t.Error("Matches in schedule location = false, want true")
	}
	for _, instant := range []time.Time{
		time.Date(2026, 12, 28, 14, 30, 16, 0, time.UTC),
		time.Date(2026, 12, 28, 14, 30, 15, 1, time.UTC),
		time.Date(2026, 12, 28, 14, 31, 15, 0, time.UTC),
		{},
	} {
		if schedule.Matches(instant) {
			t.Errorf("Matches(%s) = true, want false", instant)
		}
	}
}

func TestSecondsFoldRule(t *testing.T) {
	// 2026-11-01 America/New_York falls back 02:00 EDT to 01:00 EST:
	// 01:30:15 occurs at 05:30:15Z and 06:30:15Z.
	anchor := time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC)
	first := time.Date(2026, 11, 1, 5, 30, 15, 0, time.UTC)
	second := time.Date(2026, 11, 1, 6, 30, 15, 0, time.UTC)

	fixed := mustParseSeconds(t, "15 30 1 * * *", "America/New_York", wallcron.Options{})
	if got := fixed.Next(anchor); !got.Equal(first) {
		t.Errorf("fixed Next = %s, want first fold %s", got, first)
	}
	if got := fixed.Next(first); got.Equal(second) {
		t.Errorf("fixed Next after first fold = second fold %s, want next day", got)
	}
	if !fixed.Matches(first) || fixed.Matches(second) {
		t.Error("fixed Matches: want first fold only")
	}

	// */60 selects second {0} with the star bit, so both folds of
	// 01:30:00 occur.
	starSecond := mustParseSeconds(t, "*/60 30 1 * * *", "America/New_York", wallcron.Options{})
	starFirst := time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC)
	starSecondFold := time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC)
	if got := starSecond.Next(starFirst); !got.Equal(starSecondFold) {
		t.Errorf("star-second Next after first fold = %s, want second fold %s", got, starSecondFold)
	}
	if !starSecond.Matches(starFirst) || !starSecond.Matches(starSecondFold) {
		t.Error("star-second Matches: want both folds")
	}
	if got := starSecond.Prev(starSecondFold.Add(time.Second)); !got.Equal(starSecondFold) {
		t.Errorf("star-second Prev = %s, want %s", got, starSecondFold)
	}

	secondOnly := mustParseSeconds(t, "15 30 1 * * *", "America/New_York", wallcron.Options{Fold: wallcron.FoldSecond})
	if got := secondOnly.Next(anchor); !got.Equal(second) {
		t.Errorf("FoldSecond Next = %s, want %s", got, second)
	}
}

func TestSecondsGapPolicies(t *testing.T) {
	// 2026-03-08 America/New_York springs forward 02:00 EST to
	// 03:00 EDT: 02:30:15 does not exist.
	anchor := time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC)
	skip := mustParseSeconds(t, "15 30 2 * * *", "America/New_York", wallcron.Options{})
	if got, want := skip.Next(anchor), time.Date(2026, 3, 9, 6, 30, 15, 0, time.UTC); !got.Equal(want) {
		t.Errorf("GapSkip Next = %s, want %s", got, want)
	}
	forward := mustParseSeconds(t, "15 30 2 * * *", "America/New_York", wallcron.Options{Gap: wallcron.GapShiftForward})
	shifted := time.Date(2026, 3, 8, 7, 30, 15, 0, time.UTC) // 03:30:15 EDT
	if got := forward.Next(anchor); !got.Equal(shifted) {
		t.Errorf("GapShiftForward Next = %s, want %s", got, shifted)
	}
	if !forward.Matches(shifted) || !forward.Matches(shifted.In(forward.Location())) {
		t.Error("GapShiftForward Matches(shifted) = false, want true in both representations")
	}
	backward := mustParseSeconds(t, "15 30 2 * * *", "America/New_York", wallcron.Options{Gap: wallcron.GapShiftBackward})
	shiftedBack := time.Date(2026, 3, 8, 6, 30, 15, 0, time.UTC) // 01:30:15 EST
	if got := backward.Next(anchor); !got.Equal(shiftedBack) {
		t.Errorf("GapShiftBackward Next = %s, want %s", got, shiftedBack)
	}
	if !backward.Matches(shiftedBack) {
		t.Error("GapShiftBackward Matches(shifted) = false, want true")
	}
	if forward.Matches(shifted.Add(time.Nanosecond)) {
		t.Error("GapShiftForward Matches(shifted + 1ns) = true, want false")
	}
	if got := backward.Prev(time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)); !got.Equal(shiftedBack) {
		t.Errorf("GapShiftBackward Prev = %s, want %s", got, shiftedBack)
	}
	if got := forward.Prev(shifted.Add(500 * time.Millisecond)); !got.Equal(shifted) {
		t.Errorf("GapShiftForward Prev(fractional) = %s, want %s", got, shifted)
	}
}

func TestSecondsCanonicalIdentity(t *testing.T) {
	five, err := wallcron.Parse("30 9 * * *", "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	zeroSecond := mustParseSeconds(t, "0 30 9 * * *", "America/New_York", wallcron.Options{})
	if !five.Equal(zeroSecond) || five.Canonical() != zeroSecond.Canonical() {
		t.Errorf("second {0} canonical = %q, want five-field %q", zeroSecond.Canonical(), five.Canonical())
	}
	descriptor := mustParseSeconds(t, "@daily", "UTC", wallcron.Options{})
	plainDaily, err := wallcron.Parse("@daily", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if !descriptor.Equal(plainDaily) {
		t.Error("@daily with Seconds should equal plain @daily")
	}
	shifted := mustParseSeconds(t, "15 30 9 * * *", "America/New_York", wallcron.Options{})
	if five.Equal(shifted) {
		t.Error("second {15} should not equal five-field")
	}
	respelt := mustParseSeconds(t, "15,45 30 9 * * *", "America/New_York", wallcron.Options{})
	reordered := mustParseSeconds(t, "45,15 30 9 * * *", "America/New_York", wallcron.Options{})
	if !respelt.Equal(reordered) {
		t.Error("reordered seconds list should compare equal")
	}
	// Star second with set {0} differs from fixed by fold mode outside
	// UTC, and agrees in UTC.
	starZero := mustParseSeconds(t, "*/60 30 9 * * *", "America/New_York", wallcron.Options{})
	if zeroSecond.Equal(starZero) {
		t.Error("star second {0} should differ from fixed second outside UTC")
	}
	starZeroUTC := mustParseSeconds(t, "*/60 30 9 * * *", "UTC", wallcron.Options{})
	zeroUTC := mustParseSeconds(t, "0 30 9 * * *", "UTC", wallcron.Options{})
	if !starZeroUTC.Equal(zeroUTC) {
		t.Error("star second {0} should equal fixed second in UTC")
	}
	// Calendar-impossible collapse ignores seconds.
	neverA := mustParseSeconds(t, "15 30 9 30 2 *", "UTC", wallcron.Options{})
	neverB, err := wallcron.Parse("0 0 31 4 *", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if !neverA.Equal(neverB) {
		t.Error("calendar-impossible seconds schedule should collapse with five-field never")
	}
	// Package-level Canonical with Seconds agrees; without, it rejects.
	canonical, err := wallcron.CanonicalWithOptions("15 30 9 * * *", "America/New_York", secondsOptions)
	if err != nil || canonical != shifted.Canonical() {
		t.Errorf("CanonicalWithOptions = (%q, %v), want %q", canonical, err, shifted.Canonical())
	}
	if _, err := wallcron.Canonical("15 30 9 * * *", "UTC"); !errors.Is(err, wallcron.ErrInvalidExpression) {
		t.Errorf("Canonical six-field error = %v, want ErrInvalidExpression", err)
	}
}

func TestSecondsSerialization(t *testing.T) {
	schedule := mustParseSeconds(t, "15 30 2 * * *", "America/New_York",
		wallcron.Options{Fold: wallcron.FoldSecond, Gap: wallcron.GapShiftForward})
	data, err := json.Marshal(schedule)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := `{"expression":"15 30 2 * * *","timezone":"America/New_York","fold":"second","gap":"shift-forward","seconds":true}`
	if string(data) != wantJSON {
		t.Errorf("MarshalJSON = %s, want %s", data, wantJSON)
	}
	var fromJSON wallcron.Schedule
	if err = json.Unmarshal(data, &fromJSON); err != nil {
		t.Fatal(err)
	}
	if !schedule.Equal(&fromJSON) || fromJSON.Options() != schedule.Options() || fromJSON.String() != schedule.String() {
		t.Errorf("JSON round trip changed schedule: %v vs %v", &fromJSON, schedule)
	}
	text, err := schedule.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	wantText := "15 30 2 * * * @ America/New_York fold=second gap=shift-forward seconds=true"
	if string(text) != wantText {
		t.Errorf("MarshalText = %q, want %q", text, wantText)
	}
	var fromText wallcron.Schedule
	if err = fromText.UnmarshalText(text); err != nil {
		t.Fatal(err)
	}
	if !schedule.Equal(&fromText) || fromText.Options() != schedule.Options() {
		t.Errorf("text round trip changed schedule: %v vs %v", &fromText, schedule)
	}
	// Descriptor with Seconds keeps its marker, so it round-trips as a
	// seconds schedule rather than a plain descriptor.
	descriptor := mustParseSeconds(t, "@daily", "UTC", wallcron.Options{})
	data, err = json.Marshal(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"expression":"@daily","timezone":"UTC","seconds":true}` {
		t.Errorf("descriptor MarshalJSON = %s", data)
	}
	var loaded wallcron.Schedule
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.Options() != secondsOptions || loaded.Fields().Seconds == nil {
		t.Errorf("descriptor round trip lost Seconds: %+v", loaded.Options())
	}
	// Explicit false values load as five-field, like explicit default
	// policy names.
	var explicitFalse wallcron.Schedule
	if err := explicitFalse.UnmarshalJSON([]byte(`{"expression":"30 9 * * *","timezone":"UTC","seconds":false}`)); err != nil {
		t.Fatal(err)
	}
	if explicitFalse.Options().Seconds {
		t.Error("seconds:false loaded as Seconds")
	}
	var explicitFalseText wallcron.Schedule
	if err := explicitFalseText.UnmarshalText([]byte("30 9 * * * @ UTC seconds=false")); err != nil {
		t.Fatal(err)
	}
	// A six-field expression without the marker is rejected, not
	// silently loaded.
	var unmarked wallcron.Schedule
	if err := unmarked.UnmarshalJSON([]byte(`{"expression":"15 30 9 * * *","timezone":"UTC"}`)); !errors.Is(err, wallcron.ErrInvalidExpression) {
		t.Errorf("unmarked six-field JSON error = %v, want ErrInvalidExpression", err)
	}
	if err := unmarked.UnmarshalText([]byte("15 30 9 * * * @ UTC")); !errors.Is(err, wallcron.ErrInvalidExpression) {
		t.Errorf("unmarked six-field text error = %v, want ErrInvalidExpression", err)
	}
}

func TestSecondsSerializationStrict(t *testing.T) {
	jsonCases := []string{
		`{"expression":"15 30 9 * * *","timezone":"UTC","seconds":"true"}`,
		`{"expression":"15 30 9 * * *","timezone":"UTC","seconds":1}`,
		`{"expression":"15 30 9 * * *","timezone":"UTC","seconds":true,"seconds":true}`,
		`{"expression":"15 30 9 * * *","timezone":"UTC","Seconds":true}`,
	}
	for _, data := range jsonCases {
		var schedule wallcron.Schedule
		if err := schedule.UnmarshalJSON([]byte(data)); !errors.Is(err, wallcron.ErrInvalidSchedule) {
			t.Errorf("UnmarshalJSON(%s) error = %v, want ErrInvalidSchedule", data, err)
		}
	}
	textCases := []string{
		"15 30 9 * * * @ UTC seconds=yes",
		"15 30 9 * * * @ UTC seconds=true seconds=true",
		"15 30 9 * * * @ UTC seconds=",
	}
	for _, text := range textCases {
		var schedule wallcron.Schedule
		if err := schedule.UnmarshalText([]byte(text)); !errors.Is(err, wallcron.ErrInvalidSchedule) {
			t.Errorf("UnmarshalText(%q) error = %v, want ErrInvalidSchedule", text, err)
		}
	}
}

func TestSecondsDenseIteration(t *testing.T) {
	schedule := mustParseSeconds(t, "* * * * * *", "UTC", wallcron.Options{})
	start := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	nextN := schedule.NextN(start, 3600)
	if len(nextN) != 3600 {
		t.Fatalf("NextN = %d occurrences, want 3600", len(nextN))
	}
	for i, occurrence := range nextN {
		want := start.Add(time.Duration(i+1) * time.Second)
		if !occurrence.Equal(want) {
			t.Fatalf("NextN[%d] = %s, want %s", i, occurrence, want)
		}
	}
	if got, want := schedule.Prev(start), start.Add(-time.Second); !got.Equal(want) {
		t.Errorf("Prev = %s, want %s", got, want)
	}
	// Dense across a fold: every second of the repeated hour occurs
	// twice under the star rule.
	fold := mustParseSeconds(t, "* * 1 * * *", "America/New_York", wallcron.Options{})
	occurrences := fold.NextN(time.Date(2026, 11, 1, 5, 59, 58, 0, time.UTC), 5)
	want := []time.Time{
		time.Date(2026, 11, 1, 5, 59, 59, 0, time.UTC),
		time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 1, 6, 0, 1, 0, time.UTC),
		time.Date(2026, 11, 1, 6, 0, 2, 0, time.UTC),
		time.Date(2026, 11, 1, 6, 0, 3, 0, time.UTC),
	}
	if !slices.EqualFunc(occurrences, want, time.Time.Equal) {
		t.Errorf("fold NextN = %v, want %v", occurrences, want)
	}
	for _, occurrence := range occurrences {
		if !fold.Matches(occurrence) {
			t.Errorf("fold occurrence %s does not match", occurrence)
		}
	}
	// Prev from the next date still examines the fold date, whose
	// last occurrence is 01:59:59 EST.
	if got, want := fold.Prev(time.Date(2026, 11, 2, 5, 0, 1, 0, time.UTC)),
		time.Date(2026, 11, 1, 6, 59, 59, 0, time.UTC); !got.Equal(want) {
		t.Errorf("fold Prev = %s, want %s", got, want)
	}
	// Prev through the repeated hour, descending.
	prev := time.Date(2026, 11, 1, 6, 0, 2, 0, time.UTC)
	for _, want := range []time.Time{
		time.Date(2026, 11, 1, 6, 0, 1, 0, time.UTC),
		time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 1, 5, 59, 59, 0, time.UTC),
	} {
		prev = fold.Prev(prev)
		if !prev.Equal(want) {
			t.Fatalf("fold Prev chain = %s, want %s", prev, want)
		}
	}
}

func TestSecondsDenseSkippedDayAndGap(t *testing.T) {
	// Every second across the Pacific/Apia skipped day
	// (2011-12-30 does not exist there): occurrences step straight
	// from 2011-12-29 23:59:59 -10:00 to 2011-12-31 00:00:00 +14:00.
	apia := mustParseSeconds(t, "* * * * * *", "Pacific/Apia", wallcron.Options{})
	occurrences := apia.NextN(time.Date(2011, 12, 30, 9, 59, 58, 0, time.UTC), 4)
	want := []time.Time{
		time.Date(2011, 12, 30, 9, 59, 59, 0, time.UTC),
		time.Date(2011, 12, 30, 10, 0, 0, 0, time.UTC),
		time.Date(2011, 12, 30, 10, 0, 1, 0, time.UTC),
		time.Date(2011, 12, 30, 10, 0, 2, 0, time.UTC),
	}
	if !slices.EqualFunc(occurrences, want, time.Time.Equal) {
		t.Errorf("Apia NextN = %v, want %v", occurrences, want)
	}
	for _, occurrence := range occurrences {
		if !apia.Matches(occurrence) {
			t.Errorf("Apia occurrence %s does not match", occurrence)
		}
	}
	if got := apia.Prev(want[1]); !got.Equal(want[0]) {
		t.Errorf("Apia Prev = %s, want %s", got, want[0])
	}
	// Every second after the New York spring gap, and Prev back
	// through it.
	ny := mustParseSeconds(t, "* * * * * *", "America/New_York", wallcron.Options{})
	occurrences = ny.NextN(time.Date(2026, 3, 8, 6, 59, 58, 0, time.UTC), 4)
	want = []time.Time{
		time.Date(2026, 3, 8, 6, 59, 59, 0, time.UTC),
		time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC),
		time.Date(2026, 3, 8, 7, 0, 1, 0, time.UTC),
		time.Date(2026, 3, 8, 7, 0, 2, 0, time.UTC),
	}
	if !slices.EqualFunc(occurrences, want, time.Time.Equal) {
		t.Errorf("New York gap NextN = %v, want %v", occurrences, want)
	}
	if got := ny.Prev(want[1]); !got.Equal(want[0]) {
		t.Errorf("New York gap Prev = %s, want %s", got, want[0])
	}
}

func TestSparseFoldStartWall(t *testing.T) {
	// Regression: the fold-start wall time itself, anchored at its
	// first-fold instant, must still produce its second-fold
	// occurrence when no later combination that date can.
	for _, fold := range []wallcron.FoldPolicy{wallcron.FoldBoth, wallcron.FoldSecond} {
		schedule := mustParseSeconds(t, "0 0 1 * * *", "America/New_York", wallcron.Options{Fold: fold})
		for _, anchor := range []time.Time{
			time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC),
			time.Date(2026, 11, 1, 5, 0, 0, 500_000_000, time.UTC),
		} {
			if got, want := schedule.Next(anchor), time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC); !got.Equal(want) {
				t.Errorf("fold %v Next(%s) = %s, want second fold %s", fold, anchor, got, want)
			}
		}
	}
	// Midnight fold, five-field: Goose Bay fell back over midnight.
	goose, err := wallcron.ParseWithOptions("0 0 * * *", "America/Goose_Bay",
		wallcron.Options{Fold: wallcron.FoldBoth})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := goose.Next(time.Date(2010, 11, 7, 3, 0, 0, 0, time.UTC)),
		time.Date(2010, 11, 7, 4, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Goose Bay Next = %s, want second fold %s", got, want)
	}
}

func TestSecondsNextAfterWithOptions(t *testing.T) {
	next, err := wallcron.NextAfterWithOptions("15 30 9 * * *", "UTC", secondsOptions,
		time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 28, 9, 30, 15, 0, time.UTC); !next.Equal(want) {
		t.Errorf("NextAfterWithOptions = %s, want %s", next, want)
	}
	prev, err := wallcron.PrevBeforeWithOptions("15 30 9 * * *", "UTC", secondsOptions,
		time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 27, 9, 30, 15, 0, time.UTC); !prev.Equal(want) {
		t.Errorf("PrevBeforeWithOptions = %s, want %s", prev, want)
	}
}
