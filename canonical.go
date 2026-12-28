package wallcron

import (
	"sort"
	"strconv"
	"strings"
)

// Canonical returns the schedule's opaque, versioned identity key:
// "wc1:" followed by the normalized scheduling rule and the canonical
// timezone name. Two schedules are Equal exactly when their canonical
// strings are equal (same library and catalog version).
//
// The normalized rule is the reduced calendar predicate plus the fold
// mode: descriptors expanded, names and leading zeros resolved to sorted
// value sets, the day predicate reduced to the calendar dates it
// matches, and the fall-back fold mode recorded. This is normalized
// scheduling-rule equality, not "fires at the same instants": equal
// schedules occur identically under the same runtime timezone rules, but
// schedules that happen to fire identically can compare distinct. In
// particular the timezone compares by canonical catalog name, not by
// offset rules (Europe/Paris and Europe/Berlin compare distinct); the
// fold mode is recorded outside UTC whether or not the zone ever folds a
// selected wall time, with one pinned exception: in UTC, which never
// folds, "0 * * * *" and "0 0-23 * * *" compare equal, while in
// Asia/Kolkata and America/New_York they compare distinct; and a wall
// time that always falls in a gap keeps its satisfiable predicate, so an
// all-gap schedule compares distinct from a calendar-impossible one.
//
// Calendar-impossible schedules are the one collapse across time fields:
// a day predicate matching no date reduces to a single empty form per
// canonical timezone, regardless of minute, hour and fold mode, so
// February 30 and April 31 compare equal in the same timezone.
//
// Stability: the wc1 encoding and normalization are stable; a future
// normalization change is wc2, never a silent wc1 change. Catalog
// identity changes (a canonical name becoming an alias, or the reverse)
// can still change a wc1 string and are called out in release notes.
// Canonical strings are not parseable and are not a storage format;
// store the marshaled form, or Expression and Timezone, instead.
func (s *Schedule) Canonical() string {
	s.mustValid()
	return s.canonical
}

// Canonical returns the canonical form of a schedule; see
// Schedule.Canonical. Identity depends only on the expression and the
// catalog, so Canonical consults the catalog only: it does not load
// runtime timezone rules, does not check occurrence, and succeeds for
// a catalog timezone whose rules the runtime cannot load (where Parse
// fails with ErrTimezoneUnavailable).
func Canonical(expression, timezone string) (string, error) {
	_, parsed, err := parseExpression(expression)
	if err != nil {
		return "", err
	}
	zone, err := CanonicalTimezone(timezone)
	if err != nil {
		return "", err
	}
	return canonicalString(parsed, zone), nil
}

// canonicalString renders the full versioned identity key for parsed
// fields in a canonical catalog timezone.
func canonicalString(fields []parsedField, timezone string) string {
	return "wc1:" + canonicalExpression(fields, timezone) + " @ " + timezone
}

// maxDayOfMonth is the largest day-of-month that exists in each month in
// some year (February counts leap years, so 29). Indexed by month-1.
var maxDayOfMonth = []int{31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

// canonicalExpression renders the schedule's wall-clock predicate and
// fall-back fold mode in a normalized form: minute, hour and month as
// sorted value sets (so respellings such as @daily vs "0 0 * * *", MON
// vs 1, SUN vs 7, leading zeros and reordered lists compare equal), a
// trailing fold-mode token, and the day-of-month/day-of-week predicate
// reduced to a representative that depends only on which calendar dates
// match. The fold mode is part of the schedule's firing instants, not
// just its spelling: "0 * * * *" fires at both instants of an ambiguous
// wall time while "0 0-23 * * *" fires only at the first, and
// "*/1 0 * * *" likewise differs from "0-59 0 * * *", so the token
// separates them. Only the combined mode matters, because whether
// the minute field, the hour field or both carry the star bit alone
// decides both-folds versus first-fold firing; which field
// carries it does not change the instants when the value sets agree.
// UTC is the exception: it never folds, so the token is normalized
// there and "* * * * *" and "0-59 0-23 * * *" compare equal in UTC
// (including through aliases that canonicalize to UTC) while staying
// distinct in every other timezone.
//
//   - Day-of-month values that exist in none of the selected months are
//     dropped ("30,31" in April is "30"; "31" in April alone never
//     matches by day-of-month).
//   - In OR mode (both day fields restricted), a day-of-month set
//     covering every existing date of the selected months, or a full
//     day-of-week set, makes the day predicate unrestricted within those
//     months ("1-31 * MON" and "13 * SUN-SAT" are both daily). A
//     day-of-month set that never matches leaves the weekday predicate
//     ("31 4 MON" is Mondays in April).
//   - In AND mode (either day field carries the star bit), months in
//     which no selected day-of-month exists are dropped ("31 1,4 *" is
//     January 31), a day-of-month set covering every existing date of
//     the remaining months is rendered as the full set, and the star
//     annotation is fixed to the day-of-week side: which field carried
//     the star bit (or both, as in "*/2 * */2") does not change the
//     predicate, only the value sets do. The annotation still separates
//     AND from OR for identical value sets: "*/2 * MON" (odd-date
//     Mondays) differs from "1-31/2 * MON" (odd dates or Mondays).
//   - A day predicate that matches no date at all (AND mode with a
//     day-of-month set existing in none of the selected months, such as
//     "31 4 *" or "31 4 */2") renders as "never", whatever the time
//     fields and fold mode say: it has no firing instants either way.
//
// Covering is judged against the selected months, so "1-29 2 *" is every
// day in February while "1-29 2,3 *" is not every day in March, and
// "1-28 2 *" misses leap day. With the timezone held fixed, two
// schedules share a canonical form exactly when their wall-clock
// predicates match the same dates and times and their fold modes agree
// (in UTC the fold mode is normalized away, so agreement is automatic);
// see Schedule.Canonical for the limits of that statement. The timezone
// is the canonical zone name, so aliases of UTC normalize too.
func canonicalExpression(fields []parsedField, timezone string) string {
	months := fields[monthField].values
	dayOfMonth := fields[dayOfMonthField]
	dayOfWeek := fields[dayOfWeekField]
	existing := existingDayOfMonth(dayOfMonth.values, months)

	if !dayOfMonth.star && !dayOfWeek.star {
		// OR mode: either day field matching suffices.
		if len(existing) > 0 {
			if coversMonths(existing, months) || len(dayOfWeek.values) == len(fullDayOfWeek) {
				return renderCanonical(fields, timezone, fullDayOfMonth, true, months, fullDayOfWeek, true)
			}
			return renderCanonical(fields, timezone, existing, false, months, dayOfWeek.values, false)
		}
		// The day-of-month never matches, so the predicate is the
		// weekday set within the selected months: fall through to the
		// AND representative with a full day-of-month set.
		existing = fullDayOfMonth
	}

	// AND mode: both day fields must match.
	if len(existing) == 0 {
		return "never"
	}
	keptMonths := monthsWithExistingDay(existing, months)
	if coversMonths(existing, keptMonths) {
		if len(dayOfWeek.values) == len(fullDayOfWeek) {
			return renderCanonical(fields, timezone, fullDayOfMonth, true, keptMonths, fullDayOfWeek, true)
		}
		existing = fullDayOfMonth
	}
	return renderCanonical(fields, timezone, existing, false, keptMonths, dayOfWeek.values, true)
}

// fullDayOfMonth and fullDayOfWeek are the unrestricted day value sets.
// They are only read, never mutated.
var (
	fullDayOfMonth = []int{
		1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16,
		17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31,
	}
	fullDayOfWeek = []int{0, 1, 2, 3, 4, 5, 6}
)

// existingDayOfMonth drops day-of-month values that exist in none of the
// selected months.
func existingDayOfMonth(days, months []int) []int {
	existing := make([]int, 0, len(days))
	for _, day := range days {
		for _, month := range months {
			if day <= maxDayOfMonth[month-1] {
				existing = append(existing, day)
				break
			}
		}
	}
	return existing
}

// monthsWithExistingDay keeps the months in which at least one of the
// day-of-month values exists.
func monthsWithExistingDay(days, months []int) []int {
	kept := make([]int, 0, len(months))
	for _, month := range months {
		for _, day := range days {
			if day <= maxDayOfMonth[month-1] {
				kept = append(kept, month)
				break
			}
		}
	}
	return kept
}

// coversMonths reports whether the day-of-month set contains every date
// that exists in the given months.
func coversMonths(days, months []int) bool {
	for _, month := range months {
		for day := 1; day <= maxDayOfMonth[month-1]; day++ {
			if !containsValue(days, day) {
				return false
			}
		}
	}
	return true
}

// renderCanonical renders the minute/hour value sets, the normalized
// day predicate with representative star flags, and the fold mode.
func renderCanonical(fields []parsedField, timezone string, days []int, daysStar bool, months, weekdays []int, weekdaysStar bool) string {
	return strings.Join([]string{
		joinValues(fields[minuteField].values),
		joinValues(fields[hourField].values),
		joinValues(days) + starSuffix(daysStar),
		joinValues(months),
		joinValues(weekdays) + starSuffix(weekdaysStar),
		foldMode(fields, timezone),
	}, " ")
}

// foldMode names the schedule's fall-back behavior: both instants of an
// ambiguous wall time when the minute or hour field carries the star
// bit, the first instant only when both are fixed. In UTC there is no
// fold to behave in, so both spellings normalize to the same token and
// compare equal; every other timezone keeps the distinction, even one
// that currently observes no daylight saving.
func foldMode(fields []parsedField, timezone string) string {
	if timezone == DefaultTimezone {
		return "no-fold"
	}
	if fields[minuteField].star || fields[hourField].star {
		return "both-folds"
	}
	return "first-fold"
}

// bothFolds reports whether the schedule fires at both instants of an
// ambiguous wall time; see foldMode.
func (s *Schedule) bothFolds() bool {
	return s.fields[minuteField].star || s.fields[hourField].star
}

func starSuffix(star bool) string {
	if star {
		return ":star"
	}
	return ":restricted"
}

// joinValues renders a sorted value set as comma-separated decimals.
func joinValues(values []int) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = strconv.Itoa(value)
	}
	return strings.Join(parts, ",")
}

// containsValue reports whether value is in the sorted values.
func containsValue(values []int, value int) bool {
	index := sort.SearchInts(values, value)
	return index < len(values) && values[index] == value
}
