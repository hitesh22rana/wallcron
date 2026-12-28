package wallcron_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hitesh22rana/wallcron"
)

func ExampleParse() {
	schedule, err := wallcron.Parse("30 9 * * MON-FRI", "Asia/Kolkata")
	if err != nil {
		panic(err)
	}
	fmt.Println(schedule.Expression(), schedule.Timezone())
	fmt.Println(schedule.Next(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)).Format(time.RFC3339))
	// Output:
	// 30 9 * * MON-FRI Asia/Kolkata
	// 2026-01-02T04:00:00Z
}

func ExampleNextAfter() {
	next, err := wallcron.NextAfter("@daily", "America/New_York", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	if err != nil {
		panic(err)
	}
	fmt.Println(next.Format(time.RFC3339))
	// Output: 2026-01-02T05:00:00Z
}

func ExampleSchedule_ValidateAt() {
	// Parse accepts an impossible schedule; validation is explicit and
	// anchored.
	schedule, err := wallcron.Parse("0 0 30 2 *", "UTC")
	if err != nil {
		panic(err)
	}
	err = schedule.ValidateAt(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	fmt.Println(errors.Is(err, wallcron.ErrNoOccurrence))
	// Output: true
}

func ExampleSchedule_Canonical() {
	a, err := wallcron.Parse("@daily", "Etc/UTC")
	if err != nil {
		panic(err)
	}
	b, err := wallcron.Parse("0 0 * * *", "UTC")
	if err != nil {
		panic(err)
	}
	fmt.Println(a.Equal(b), a.Canonical() == b.Canonical())
	// Output: true true
}

func ExampleCanonicalTimezone() {
	name, err := wallcron.CanonicalTimezone("us/eastern")
	fmt.Println(name, err, wallcron.TimezoneCatalogVersion())
	// Output: America/New_York <nil> 2026f
}

func ExampleTimezones() {
	zones := wallcron.Timezones()
	// Canonical names only, sorted; aliases such as US/Eastern are
	// accepted by Parse but resolve to a listed name.
	fmt.Println(len(zones), zones[0], zones[len(zones)-1])
	// Output: 343 Africa/Abidjan UTC
}

func ExampleSchedule_Matches() {
	schedule, err := wallcron.Parse("30 1 * * *", "America/New_York")
	if err != nil {
		panic(err)
	}
	// 2026-11-01 fall-back: 01:30 occurs at 05:30Z and 06:30Z; fixed
	// fields match only the first instant.
	fmt.Println(schedule.Matches(time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC)))
	fmt.Println(schedule.Matches(time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC)))
	// Output:
	// true
	// false
}

func ExamplePrevBefore() {
	prev, err := wallcron.PrevBefore("@daily", "America/New_York", time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC))
	if err != nil {
		panic(err)
	}
	fmt.Println(prev.Format(time.RFC3339))
	// Output: 2026-01-02T05:00:00Z
}

func ExampleSchedule_NextN() {
	schedule, err := wallcron.Parse("0 * * * *", "America/New_York")
	if err != nil {
		panic(err)
	}
	// Fall-back: the star hour fires at both 01:00 instants.
	for _, next := range schedule.NextN(time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC), 3) {
		fmt.Println(next.Format(time.RFC3339))
	}
	// Output:
	// 2026-11-01T05:00:00Z
	// 2026-11-01T06:00:00Z
	// 2026-11-01T07:00:00Z
}

func ExampleSchedule_Between() {
	schedule, err := wallcron.Parse("30 9 * * MON-FRI", "Asia/Kolkata")
	if err != nil {
		panic(err)
	}
	// (start, end]: strictly after start, at or before end. The
	// sequence is lazy; breaking stops the search.
	start := time.Date(2026, 1, 2, 4, 0, 0, 0, time.UTC)
	end := time.Date(2026, 1, 6, 4, 0, 0, 0, time.UTC)
	for occurrence := range schedule.Between(start, end) {
		fmt.Println(occurrence.Format(time.RFC3339))
	}
	// Output:
	// 2026-01-05T04:00:00Z
	// 2026-01-06T04:00:00Z
}

func ExampleSchedule_MarshalJSON() {
	schedule, err := wallcron.Parse("30 9 * * MON-FRI", "Asia/Kolkata")
	if err != nil {
		panic(err)
	}
	data, err := json.Marshal(schedule)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(data))
	var loaded wallcron.Schedule
	if err := json.Unmarshal(data, &loaded); err != nil {
		panic(err)
	}
	fmt.Println(schedule.Equal(&loaded), loaded.String())
	// Output:
	// {"expression":"30 9 * * MON-FRI","timezone":"Asia/Kolkata"}
	// true 30 9 * * MON-FRI @ Asia/Kolkata
}

func ExampleParseWithOptions() {
	// 2026-03-08 in America/New_York springs forward over 02:30.
	// GapShiftForward moves it to 03:30 EDT instead of skipping the day.
	schedule, err := wallcron.ParseWithOptions("30 2 * * *", "America/New_York",
		wallcron.Options{Gap: wallcron.GapShiftForward})
	if err != nil {
		panic(err)
	}
	fmt.Println(schedule.Next(time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC)).Format(time.RFC3339))
	fmt.Println(schedule.String())
	// Output:
	// 2026-03-08T07:30:00Z
	// 30 2 * * * @ America/New_York gap=shift-forward
}

func ExampleSchedule_Fields() {
	schedule, err := wallcron.Parse("30 9 * * MON-FRI", "Asia/Kolkata")
	if err != nil {
		panic(err)
	}
	fields := schedule.Fields()
	fmt.Println(fields.Minutes, fields.Hours, fields.DaysOfWeek, fields.Seconds)
	// Output:
	// [30] [9] [1 2 3 4 5] []
}

func ExampleParseWithOptions_seconds() {
	// A leading seconds field is opt-in: Parse stays five-field.
	schedule, err := wallcron.ParseWithOptions("15 30 9 * * *", "UTC",
		wallcron.Options{Seconds: true})
	if err != nil {
		panic(err)
	}
	fmt.Println(schedule.Next(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)).Format(time.RFC3339))
	fmt.Println(schedule.String())
	// Output:
	// 2026-12-28T09:30:15Z
	// 15 30 9 * * * @ UTC seconds=true
}
