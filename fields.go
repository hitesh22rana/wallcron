package wallcron

import "slices"

// Fields is a snapshot of a schedule's parsed field value sets and
// the star bits that carry semantics, for schedule editors,
// validators with custom rules and migration tooling. Value sets are
// sorted canonical values: day-of-week 7 is already Sunday 0, names
// and steps are expanded, and a descriptor reports its expansion.
// Seconds is nil for a five-field schedule, whose second is fixed at
// zero, and the expanded set for a schedule parsed with
// Options.Seconds (a descriptor there reports {0}).
//
// The star bits are exposed because they carry semantics a value set
// cannot: SecondStar, MinuteStar and HourStar decide the default
// fold rule, and DayOfMonthStar and DayOfWeekStar decide the day
// AND/OR rule. The month star bit carries no semantics beyond its
// value set and is not exposed; Expression preserves the original
// spelling when that matters. Fields is a snapshot, not a storage
// form: store the marshaled form, or Expression, Timezone and
// Options as Go values reparsed with ParseWithOptions, not a direct
// encoding of Options or Fields. Minor releases may append fields,
// existing fields keep their order, type and tags, and no
// unexported fields are added, so construct expected Fields values
// with field names, not positionally. A new field may be non-zero
// for schedules that already exist, and struct evolution is
// source-compatible only: appending a field necessarily changes
// the underlying type, and reflect.DeepEqual, reflection, fmt
// output, direct encoding of a Fields value, and reliance on its
// exact structural identity, including assignment or conversion to
// or from an independently declared matching struct type, are not
// promised.
type Fields struct {
	Seconds     []int
	Minutes     []int
	Hours       []int
	DaysOfMonth []int
	Months      []int
	DaysOfWeek  []int // 0 is Sunday

	SecondStar     bool
	MinuteStar     bool
	HourStar       bool
	DayOfMonthStar bool
	DayOfWeekStar  bool
}

// Fields returns the schedule's parsed fields as fresh copies:
// mutating a returned slice does not affect the schedule or later
// Fields calls.
func (s *Schedule) Fields() Fields {
	s.mustValid()
	fields := Fields{
		Minutes:        slices.Clone(s.fields[minuteField].values),
		Hours:          slices.Clone(s.fields[hourField].values),
		DaysOfMonth:    slices.Clone(s.fields[dayOfMonthField].values),
		Months:         slices.Clone(s.fields[monthField].values),
		DaysOfWeek:     slices.Clone(s.fields[dayOfWeekField].values),
		MinuteStar:     s.fields[minuteField].star,
		HourStar:       s.fields[hourField].star,
		DayOfMonthStar: s.fields[dayOfMonthField].star,
		DayOfWeekStar:  s.fields[dayOfWeekField].star,
	}
	if s.options.Seconds {
		fields.Seconds = slices.Clone(s.fields[secondField].values)
		fields.SecondStar = s.fields[secondField].star
	}
	return fields
}
