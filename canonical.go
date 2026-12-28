package wallcron

import (
	"slices"
	"strconv"
	"strings"
)

// Canonical returns the schedule's opaque, versioned identity key:
// "wc1:" followed by the normalized scheduling rule and the canonical
// timezone name. Two valid schedules are Equal exactly when their
// canonical strings are equal (identity is stable across the whole
// v1 line, catalog updates included); invalid (nil or zero)
// schedules are Equal to each other and have no canonical string, so
// check IsZero before deduping by Canonical.
//
// The normalized rule is the reduced calendar predicate plus the fold
// mode and gap policy: descriptors expanded, names and leading zeros resolved to sorted
// value sets, the day predicate reduced to the calendar dates it
// matches, and the fall-back fold mode recorded. This is normalized
// scheduling-rule equality, not "fires at the same instants": equal
// schedules occur identically under the same runtime timezone rules, but
// schedules that happen to fire identically can compare distinct. In
// particular the timezone compares by canonical catalog name, not by
// offset rules (Europe/Paris and Europe/Berlin compare distinct); the
// fold mode and gap policy are recorded outside UTC whether or not the
// zone ever folds or gaps a selected wall time, with one pinned
// exception: in UTC, which never
// folds, "0 * * * *" and "0 0-23 * * *" compare equal, while in
// Asia/Kolkata and America/New_York they compare distinct; and a wall
// time that always falls in a gap keeps its satisfiable predicate, so an
// all-gap schedule compares distinct from a calendar-impossible one, and
// a gap-shifted schedule compares distinct from the same expression
// with GapSkip. Policies that fire identically to the default (an
// explicit FoldFirst on fixed fields, FoldBoth on star fields) share
// the default identity; in UTC, which neither folds nor gaps, every
// policy normalizes away.
//
// Calendar-impossible schedules are the one collapse across time fields:
// a day predicate matching no date reduces to a single empty form per
// canonical timezone, regardless of second, minute, hour, fold mode
// and gap policy, so
// February 30 and April 31 compare equal in the same timezone.
//
// Stability: within v1, Canonical keeps returning the exact same
// string for every schedule an earlier v1 release accepted, subject
// only to the bug-fix and security exceptions in the README
// versioning contract: a patch may correct an identity that
// contradicted the documented normalization, called out in the
// changelog, without minting wc2. A minor release may add wc1 parts
// or tokens only for schedules using new opt-in behavior, a new
// policy value or an extended grammar; that stays wc1.
// Renormalizing existing schedules is wc2 in a new major module
// version, never a silent wc1 change. Within v1 a timezone catalog
// update only adds names and aliases: it never removes an accepted
// name or changes which canonical name an existing name resolves
// to, so a catalog update cannot change an existing schedule's wc1
// string.
// Canonical strings are opaque, not parseable and not a storage
// format: compare or hash them whole, and do not parse, split or
// shape-validate them. Store the marshaled form, or Expression,
// Timezone and Options as Go values reparsed with ParseWithOptions,
// instead; a direct encoding of Options is not a storage format.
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
	return CanonicalWithOptions(expression, timezone, Options{})
}

// CanonicalWithOptions is Canonical with explicit fold and gap
// policies and the optional seconds field: the effective policies
// and the seconds value set join the identity, so schedules
// whose firing differs only in how they treat a fold or a gap compare
// distinct outside UTC, while a policy that fires like the default
// shares the default identity.
// Like Canonical it consults the catalog only. An out-of-range policy
// value fails with ErrInvalidOptions.
func CanonicalWithOptions(expression, timezone string, options Options) (string, error) {
	if err := options.validate(); err != nil {
		return "", err
	}
	_, parsed, err := parseExpression(expression, options.Seconds)
	if err != nil {
		return "", err
	}
	zone, err := CanonicalTimezone(timezone)
	if err != nil {
		return "", err
	}
	return canonicalString(parsed, zone, options), nil
}

// canonicalString renders the full versioned identity key for parsed
// fields in a canonical catalog timezone.
func canonicalString(fields []parsedField, timezone string, options Options) string {
	return "wc1:" + canonicalExpression(fields, timezone, options) + " @ " + timezone
}

// maxDayOfMonth is the largest day-of-month that exists in each month in
// some year (February counts leap years, so 29). Indexed by month-1.
var maxDayOfMonth = []int{31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

// canonicalExpression renders the schedule's wall-clock predicate,
// effective fold mode and gap policy in a normalized form: second
// (only when not exactly {0}), minute, hour and month as
// sorted value sets (so respellings such as @daily vs "0 0 * * *", MON
// vs 1, SUN vs 7, leading zeros and reordered lists compare equal), a
// trailing fold-mode token (plus a gap token for a shift policy), and
// the day-of-month/day-of-week predicate
// reduced to a representative that depends only on which calendar dates
// match. The fold mode is part of the schedule's firing instants, not
// just its spelling: "0 * * * *" fires at both instants of an ambiguous
// wall time while "0 0-23 * * *" fires only at the first, and
// "*/1 0 * * *" likewise differs from "0-59 0 * * *", so the token
// separates them. Only the combined mode matters, because whether
// any of the second, minute or hour fields carries the star bit alone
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
//     fields, fold mode and gap policy say: it has no firing instants
//     either way.
//
// Covering is judged against the selected months, so "1-29 2 *" is every
// day in February while "1-29 2,3 *" is not every day in March, and
// "1-28 2 *" misses leap day. With the timezone held fixed, two
// schedules share a canonical form exactly when their wall-clock
// predicates match the same dates and times and their effective fold
// modes and gap policies agree (in UTC both are normalized away, so
// agreement is automatic);
// see Schedule.Canonical for the limits of that statement. The timezone
// is the canonical zone name, so aliases of UTC normalize too.
func canonicalExpression(fields []parsedField, timezone string, options Options) string {
	months := fields[monthField].values
	dayOfMonth := fields[dayOfMonthField]
	dayOfWeek := fields[dayOfWeekField]
	existing := existingDayOfMonth(dayOfMonth.values, months)

	if !dayOfMonth.star && !dayOfWeek.star {
		// OR mode: either day field matching suffices.
		if len(existing) > 0 {
			if coversMonths(existing, months) || len(dayOfWeek.values) == len(fullDayOfWeek) {
				return renderCanonical(fields, timezone, options, fullDayOfMonth, true, months, fullDayOfWeek, true)
			}
			return renderCanonical(fields, timezone, options, existing, false, months, dayOfWeek.values, false)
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
			return renderCanonical(fields, timezone, options, fullDayOfMonth, true, keptMonths, fullDayOfWeek, true)
		}
		existing = fullDayOfMonth
	}
	return renderCanonical(fields, timezone, options, existing, false, keptMonths, dayOfWeek.values, true)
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

// The longest selected month contains every day that exists in any of them.
func lastSelectedDay(months []int) int {
	last := 0
	for _, month := range months {
		last = max(last, maxDayOfMonth[month-1])
	}
	return last
}

func existingDayOfMonth(days, months []int) []int {
	end, _ := slices.BinarySearch(days, lastSelectedDay(months)+1)
	return days[:end]
}

// A month matches at least one selected day if it contains the earliest one.
func monthsWithExistingDay(days, months []int) []int {
	kept := make([]int, 0, len(months))
	for _, month := range months {
		if days[0] <= maxDayOfMonth[month-1] {
			kept = append(kept, month)
		}
	}
	return kept
}

func coversMonths(days, months []int) bool {
	last := lastSelectedDay(months)
	return len(days) >= last && slices.Equal(days[:last], fullDayOfMonth[:last])
}

// renderCanonical renders the second/minute/hour value sets, the
// normalized day predicate with representative star flags, the
// effective fold mode, and the gap token for a shift policy. The
// seconds set renders only when it is not exactly {0}: a schedule
// firing at second zero of its minutes, five-field or six-field,
// carries no seconds token, and a seconds set beyond {0} cannot
// collide with one, since it
// adds a leading part no five-field form has. The second star bit
// needs no part of its own: it matters only through the effective
// fold mode, which the fold token already records.
func renderCanonical(fields []parsedField, timezone string, options Options, days []int, daysStar bool, months, weekdays []int, weekdaysStar bool) string {
	parts := []string{}
	if seconds := fields[secondField].values; len(seconds) != 1 || seconds[0] != 0 {
		parts = append(parts, joinValues(seconds))
	}
	parts = append(parts,
		joinValues(fields[minuteField].values),
		joinValues(fields[hourField].values),
		joinValues(days)+starSuffix(daysStar),
		joinValues(months),
		joinValues(weekdays)+starSuffix(weekdaysStar),
		foldMode(fields, timezone, options),
	)
	if token := gapMode(timezone, options); token != "" {
		parts = append(parts, token)
	}
	return strings.Join(parts, " ")
}

// gapMode names a non-default gap policy for the canonical form. The
// default GapSkip renders no token, so a default schedule carries
// no gap token; in UTC, which never gaps, every gap policy
// normalizes away.
func gapMode(timezone string, options Options) string {
	if timezone == DefaultTimezone {
		return ""
	}
	switch options.Gap {
	case GapShiftForward:
		return "gap-shift-forward"
	case GapShiftBackward:
		return "gap-shift-backward"
	case GapSkip:
		return ""
	}
	// Out-of-range values are rejected by validate at construction.
	return ""
}

// foldMode names the schedule's effective fall-back behavior: the
// explicit fold policy when one is set, otherwise both instants of an
// ambiguous wall time when the second, minute or hour field carries
// the star bit and the first instant only when all three are fixed. In UTC there is no
// fold to behave in, so both spellings normalize to the same token and
// compare equal; every other timezone keeps the distinction, even one
// that currently observes no daylight saving.
func foldMode(fields []parsedField, timezone string, options Options) string {
	if timezone == DefaultTimezone {
		return "no-fold"
	}
	selection := options.selection(fields)
	if selection == foldEvery {
		return "both-folds"
	}
	if selection == foldSecondOnly {
		return "second-fold"
	}
	return "first-fold"
}

// firesBothFolds reports whether the default fold policy fires at both
// instants of an ambiguous wall time for these fields; see foldMode.
func firesBothFolds(fields []parsedField) bool {
	return fields[secondField].star || fields[minuteField].star || fields[hourField].star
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
