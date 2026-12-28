// Package wallcron parses five-field cron schedules, and six-field
// schedules with a leading seconds field when explicitly opted in,
// and computes their occurrences in an IANA timezone.
//
// A schedule is a standard five-field cron expression (minute, hour,
// day-of-month, month, day-of-week) or one of the descriptors @yearly,
// @annually, @monthly, @weekly, @daily, @midnight and @hourly
// (descriptors are lowercase only), evaluated
// against wall-clock time in an explicit timezone. Lists, ranges, steps
// and three-letter month/weekday names in any case are supported, as is
// day-of-week 7 for Sunday. A leading seconds field (second, minute,
// hour, day-of-month, month, day-of-week) is accepted only with
// Options.Seconds set, through ParseWithOptions: Parse itself stays
// five-field, so a six-field expression is never silently accepted
// where a five-field one was meant. Descriptors with Options.Seconds
// fire at second zero of the descriptor's minute.
// @every, TZ=/CRON_TZ= prefixes, "?" placeholders and
// signed numbers are rejected: the timezone is a separate, explicit input.
//
// The day rule follows Vixie cron: a day field starting with "*"
// (including a stepped form such as "*/2") carries the star bit, and when
// either day field carries it both fields must match (the stepped set
// still restricts); only when both day fields are restricted (neither
// starts with "*") does either field matching suffice. The star bit is a
// property of the first character of the field, so "*/5,0" and "0,*/5"
// are different schedules even though they select the same values.
//
// By default, wall-clock times in a daylight-saving gap do not occur,
// and ambiguous wall-clock times during fall-back depend on the second,
// minute and hour fields: when any of them carries the star bit the
// schedule occurs at both instants of the repeated wall time; when all
// are fixed it occurs once, at the first (earlier) instant. A
// five-field schedule's second is fixed at zero, so the rule there is
// the minute and hour fields alone. ParseWithOptions selects
// explicit fold and gap policies instead (first, second or both fold
// instants; skip a gap wall time or shift it forward or backward by the
// length of the gap), and the policies join the canonical identity and
// the serialized form.
//
// Parse is deterministic: it validates grammar, limits and timezone
// resolution, never reads the clock, and never checks that an occurrence
// exists, so stored, historical and impossible schedules all parse.
// Occurrence validation is explicit and anchored: ValidateAt and
// NextAfter. Prev mirrors Next in reverse, NextN and Between
// iterate occurrences forward as repeated Next (Between lazily, over
// (start, end]), and Matches reports whether an instant is an
// occurrence, by local wall time. Timezone names are resolved against
// the built-in catalog (see Timezones and TimezoneCatalogVersion),
// which bounds identifiers only; the transition rules themselves come
// from the runtime timezone database.
// Parse is therefore clock-independent but runtime timezone availability
// dependent: a catalog name the runtime cannot load fails with
// ErrTimezoneUnavailable.
//
// A Schedule is immutable after construction, safe for concurrent
// use, and must be constructed with Parse or loaded with
// UnmarshalJSON or
// UnmarshalText, or ParseWithOptions for explicit fold and gap
// policies or a seconds field. Fields exposes the parsed field value
// sets and the star bits that carry semantics. The zero value and a
// nil *Schedule are invalid: IsZero reports them, so an optional or
// possibly-missing schedule can be checked at a data boundary.
// ValidateAt reports a nil or zero receiver as ErrInvalidSchedule
// instead of panicking, and MarshalJSON and MarshalText report a
// zero Schedule the same way (a nil *Schedule marshals as JSON null
// through encoding/json; calling the marshal methods directly on a
// nil *Schedule panics on the value-receiver dereference). String and
// Equal are total: String renders an invalid schedule as "wallcron:
// invalid schedule", and two invalid schedules are Equal while an
// invalid and a valid one are not. The
// remaining methods (Next, Prev, NextN, Between, Matches, Expression,
// Timezone, Location, Canonical, Options, Fields) panic on a nil or
// zero receiver, because they have no error channel and a lying zero
// return would silently disable a job; the unmarshal methods
// populate a zero receiver. Do not unmarshal into a
// Schedule concurrently with using it. A Schedule marshals as its
// expression and timezone (JSON object or "<expression> @
// <timezone>" text, with fold and gap policy fields or suffixes when
// they are not the defaults) and loads back through ParseWithOptions;
// the canonical form is an identity key, not a storage format.
//
// Version 1 is a stability commitment under semantic versioning; the
// README "Versioning and stability" section is the full contract.
// Within the v1 line the exported API stays source compatible, the
// documented semantics keep their meaning, serialized forms
// conforming to the documented format keep loading with the same
// meaning where the runtime can load the timezone, and Canonical
// keeps returning the same wc1 identity for the same schedule:
// timezone catalog updates only add names and aliases, and a
// normalization change is wc2 in a new major module version, never a
// silent wc1 change. Minor releases may add exported API other than
// methods that would change interface satisfaction in encoding or
// formatting paths, opt-in Options fields whose zero value preserves
// current behavior, and new Fields snapshot fields, with no
// unexported fields added to either (construct both with field
// names, not positionally; Options stays comparable),
// appended policy constants keeping existing values and serialized
// names, sentinel errors for new failure modes, grammar extensions
// where rejection is not promised and that do not change canonical
// forms or sentinel classification of input that stays rejected,
// catalog additions in minor releases, new data/timezones.json
// fields, and opt-in behavior with new optional serialized fields that
// older readers reject rather than guess at. Errors keep wrapping the
// same sentinel, exactly one per error; match them with errors.Is,
// since message text is not API. The Go 1.23 floor holds and the
// module stays dependency-free for the whole v1 line. Runtime
// timezone rules are not pinned: occurrence instants and timezone
// availability follow the runtime timezone database. Bug fixes that
// bring behavior back in line with the documented contract
// (including correcting a wc1 identity, without minting wc2), and
// security fixes that must narrow accepted input, may ship in a
// patch release even where the wrong result was observable.
package wallcron

import (
	"fmt"
	"strings"
	"time"
)

const (
	// DefaultTimezone applies when no timezone is supplied.
	DefaultTimezone = "UTC"
	// MaxExpressionLength bounds the whitespace-normalized expression,
	// in bytes. It does not bound raw input work: services accepting
	// untrusted input should bound raw size at their transport layer.
	MaxExpressionLength = 256
	// MaxTimezoneLength bounds the trimmed timezone name, in bytes.
	MaxTimezoneLength = 64
	// MaxStep bounds step values. It is a dialect restriction of this
	// grammar, not a scheduling limit.
	MaxStep = 10000
)

// horizonDays bounds the search for an occurrence in either direction. Under the
// star/AND day rule a schedule can pin a single calendar date to a single
// weekday (for example February 29 on a Sunday, "0 0 29 2 */7"), whose
// longest gap is forty years (2088 to 2128, across the non-leap century
// year 2100); sparser-looking stepped forms only add occurrences on top
// of such a singleton, so forty years is the longest date-predicate gap.
// A daylight-saving gap can also swallow an occurrence, pushing the next
// one a further gap out. Four hundred years is one full Gregorian cycle,
// so the search window contains every calendar date/weekday combination
// at least once; the day walk is bounded by the days in the selected
// months over that span. Any 400 consecutive years contain exactly 97
// leap days, hence 400*365+97 = 146097 days (an exact number of weeks).
// The count is a civil-arithmetic constant, not derived from
// time.Time.Sub: a time.Duration saturates at roughly 292 years, so
// subtracting dates 400 years apart silently yields 106751 days.
const horizonDays = 146097

var descriptors = map[string]string{
	"@yearly":   "0 0 1 1 *",
	"@annually": "0 0 1 1 *",
	"@monthly":  "0 0 1 * *",
	"@weekly":   "0 0 * * 0",
	"@daily":    "0 0 * * *",
	"@midnight": "0 0 * * *",
	"@hourly":   "0 * * * *",
}

type fieldSpec struct {
	name string
	min  int
	// max is the largest canonical value: "*" and a single value with
	// a step expand up to it.
	max int
	// inputMax is the largest explicit token accepted. It exceeds max
	// only for day-of-week, where 7 is an alias spelling of Sunday
	// (0): ranges treat it positionally, as the day after Saturday,
	// so "5-7" is Friday through Sunday and "7-7" is Sunday alone,
	// while expansion canonicalizes it to 0.
	inputMax int
	names    map[string]int
	// aliases maps an accepted input value to its canonical value
	// (day-of-week 7 to Sunday 0).
	aliases map[int]int
}

var monthNames = map[string]int{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
	"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
}

var weekdayNames = map[string]int{
	"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6,
}

// Field indexes, in six-field cron expression order. A five-field
// schedule stores a fixed second of zero in secondField, so the
// occurrence engine has one shape; Options.Seconds records whether
// the caller opted into the seconds grammar.
const (
	secondField = iota
	minuteField
	hourField
	dayOfMonthField
	monthField
	dayOfWeekField
)

var fieldSpecs = []fieldSpec{
	{name: "seconds", min: 0, max: 59, inputMax: 59},
	{name: "minute", min: 0, max: 59, inputMax: 59},
	{name: "hour", min: 0, max: 23, inputMax: 23},
	{name: "day-of-month", min: 1, max: 31, inputMax: 31},
	{name: "month", min: 1, max: 12, inputMax: 12, names: monthNames},
	{
		name: "day-of-week", min: 0, max: 6, inputMax: 7,
		names: weekdayNames, aliases: map[int]int{7: 0},
	},
}

// parsedField is one cron field expanded to its canonical value set
// (day-of-week 7 is stored as Sunday 0). star reports whether the field
// carries the cron star bit: following Vixie cron, a field whose first
// character is "*" carries it, including stepped forms such as "*/2"
// (whose value set still restricts matching) and lists starting with a
// star item such as "*/2,15"; a star item later in a list ("15,*/2")
// does not. The bit decides the day-of-month/day-of-week AND/OR rule
// and, for the minute and hour fields, fall-back behavior (see
// foldMode).
type parsedField struct {
	values []int
	// mask has bit v set for each value v, for O(1) matching in Next.
	mask uint64
	star bool
}

// Schedule is a parsed cron schedule. It is opaque and immutable
// after construction (do not unmarshal into it concurrently with
// use). The zero value and a nil *Schedule are invalid: IsZero
// reports them, ValidateAt returns ErrInvalidSchedule for a nil or
// zero receiver and the marshal methods for a zero Schedule, String and
// Equal handle them without panicking, and the remaining methods panic
// on them (see the package documentation). UnmarshalJSON and
// UnmarshalText populate a
// zero receiver. Construct schedules with Parse, ParseWithOptions or
// by unmarshaling.
type Schedule struct {
	expression string
	canonical  string
	timezone   string
	location   *time.Location
	fields     []parsedField
	options    Options
	selection  foldSelection
}

// IsZero reports whether s is nil or the zero Schedule: a schedule
// that was never constructed, for example a missing JSON field, a
// failed pointer load, an optional config value or a pointer map
// lookup that found nothing. It is the boundary check for such
// schedules: check IsZero before use, or let ValidateAt report
// ErrInvalidSchedule for a nil or zero receiver and the marshal
// methods for a zero Schedule. A schedule built by Parse,
// ParseWithOptions or a successful unmarshal is never zero, even when
// it can never occur.
func (s *Schedule) IsZero() bool {
	return s == nil || s.location == nil || len(s.fields) != len(fieldSpecs) ||
		s.expression == "" || s.timezone == "" || s.canonical == ""
}

// mustValid panics on a nil or zero Schedule. It guards the methods
// with no error channel, where a silently empty schedule disabling a
// production job is the worse failure; construction is always
// through Parse, ParseWithOptions or unmarshaling, and IsZero is the
// check for a schedule that may legitimately be missing.
func (s *Schedule) mustValid() {
	if s.IsZero() {
		panic("wallcron: use of nil or zero Schedule; construct schedules with Parse or ParseWithOptions, or unmarshal into a zero Schedule")
	}
}

// invalidScheduleError is the ErrInvalidSchedule failure ValidateAt
// returns for a nil or zero receiver and the marshal methods return
// for a zero Schedule.
func invalidScheduleError() error {
	return fmt.Errorf("%w: nil or zero Schedule; construct schedules with Parse or ParseWithOptions, or unmarshal into a zero Schedule", ErrInvalidSchedule)
}

// Parse validates a cron expression and timezone and returns the
// schedule. The expression is trimmed with internal whitespace collapsed
// to single spaces (token spelling, case and descriptors are preserved);
// an empty timezone becomes UTC. The timezone is resolved against the
// catalog: any-case names and aliases canonicalize, names outside the
// catalog are rejected with ErrInvalidTimezone even if the runtime could
// load them, and a catalog name the runtime cannot load fails with
// ErrTimezoneUnavailable.
//
// Parse never reads the clock and never checks occurrence, so stored,
// historical and impossible schedules (February 30, an hour that always
// falls in a gap) all parse. Use ValidateAt or NextAfter for the
// explicit, anchored occurrence check at an input-validation boundary.
func Parse(expression, timezone string) (*Schedule, error) {
	return ParseWithOptions(expression, timezone, Options{})
}

// parseExpression validates and expands a cron expression without
// resolving a timezone, so identity (Canonical) can be computed from
// the catalog alone, without runtime timezone data. With seconds set
// the expression is six-field (second first) or a descriptor firing
// at second zero; without it the expression is five-field and the
// stored second field is fixed at zero.
func parseExpression(expression string, seconds bool) (string, []parsedField, error) {
	normalized := strings.Join(strings.Fields(expression), " ")
	if normalized == "" {
		return "", nil, fmt.Errorf("%w: cron expression is required", ErrInvalidExpression)
	}
	if len(normalized) > MaxExpressionLength {
		return "", nil, fmt.Errorf("%w: cron expression exceeds %d bytes after whitespace normalization", ErrInvalidExpression, MaxExpressionLength)
	}
	upper := strings.ToUpper(normalized)
	if strings.HasPrefix(upper, "TZ=") || strings.HasPrefix(upper, "CRON_TZ=") {
		return "", nil, fmt.Errorf("%w: cron expression must not contain a TZ= or CRON_TZ= prefix; use the timezone argument", ErrInvalidExpression)
	}
	if strings.HasPrefix(upper, "@EVERY") {
		return "", nil, fmt.Errorf("%w: @every is not supported; use a five-field cron expression, a six-field one with Options.Seconds, or a descriptor such as @daily", ErrInvalidExpression)
	}

	expanded := normalized
	if strings.HasPrefix(normalized, "@") {
		descriptor, ok := descriptors[normalized]
		if !ok {
			return "", nil, fmt.Errorf("%w: invalid cron expression %q: unrecognized descriptor", ErrInvalidExpression, normalized)
		}
		expanded = descriptor
		if seconds {
			expanded = "0 " + expanded
		}
	}
	fields := strings.Fields(expanded)
	want := len(fieldSpecs)
	if !seconds {
		want--
	}
	if len(fields) != want {
		return "", nil, fieldCountError(len(fields), seconds)
	}
	parsed := make([]parsedField, len(fieldSpecs))
	parsed[secondField] = parsedField{values: []int{0}, mask: 1}
	for i, field := range fields {
		specIndex := i
		if !seconds {
			specIndex++
		}
		fieldValues, err := parseField(field, fieldSpecs[specIndex])
		if err != nil {
			return "", nil, fmt.Errorf("%w: invalid cron expression %q: %v", ErrInvalidExpression, normalized, err) //nolint:errorlint // exactly one sentinel is the contract
		}
		parsed[specIndex] = fieldValues
	}
	return normalized, parsed, nil
}

// fieldCountError reports a wrong field count, hinting at
// Options.Seconds only when a six-field expression arrived without
// it, not when fields are simply missing.
func fieldCountError(count int, seconds bool) error {
	if seconds {
		return fmt.Errorf("%w: cron expression with Options.Seconds must have exactly six fields (second minute hour day-of-month month day-of-week)", ErrInvalidExpression)
	}
	if count == len(fieldSpecs) {
		return fmt.Errorf("%w: cron expression must have exactly five fields (minute hour day-of-month month day-of-week); a seconds field needs Options.Seconds", ErrInvalidExpression)
	}
	return fmt.Errorf("%w: cron expression must have exactly five fields (minute hour day-of-month month day-of-week)", ErrInvalidExpression)
}

// ValidateAt reports ErrNoOccurrence if the schedule has no occurrence
// strictly after after within the search horizon. The zero instant is
// reserved as the absence sentinel and is not a supported occurrence.
// It is the explicit input-validation boundary: Parse accepts impossible schedules, so a
// caller accepting new schedules validates them anchored at its own
// reference time. A nil or zero receiver reports ErrInvalidSchedule
// instead of panicking, so validation also catches a missing
// schedule.
func (s *Schedule) ValidateAt(after time.Time) error {
	if s.IsZero() {
		return invalidScheduleError()
	}
	if s.Next(after).IsZero() {
		return s.noOccurrenceError(after)
	}
	return nil
}

// NextAfter parses the schedule and returns the first occurrence strictly
// after after, in UTC. It errors with ErrNoOccurrence when the schedule
// has no occurrence within the search horizon, so callers never format a
// zero time as a scheduled instant.
func NextAfter(expression, timezone string, after time.Time) (time.Time, error) {
	schedule, err := Parse(expression, timezone)
	if err != nil {
		return time.Time{}, err
	}
	next := schedule.Next(after)
	if next.IsZero() {
		return time.Time{}, schedule.noOccurrenceError(after)
	}
	return next, nil
}

// PrevBefore parses the schedule and returns the last occurrence
// strictly before before, in UTC. It errors with ErrNoOccurrence when
// the schedule has no occurrence within the search horizon.
func PrevBefore(expression, timezone string, before time.Time) (time.Time, error) {
	schedule, err := Parse(expression, timezone)
	if err != nil {
		return time.Time{}, err
	}
	prev := schedule.Prev(before)
	if prev.IsZero() {
		return time.Time{}, schedule.noPrevOccurrenceError(before)
	}
	return prev, nil
}

func (s *Schedule) noPrevOccurrenceError(before time.Time) error {
	return fmt.Errorf("%w: cron expression %q has no occurrence within the search horizon before %s in timezone %s; check the scheduled time as well as the day-of-month and month fields",
		ErrNoOccurrence, s.expression, before.Format(time.RFC3339), s.timezone)
}

func (s *Schedule) noOccurrenceError(after time.Time) error {
	return fmt.Errorf("%w: cron expression %q has no occurrence within the search horizon after %s in timezone %s; check the scheduled time as well as the day-of-month and month fields",
		ErrNoOccurrence, s.expression, after.Format(time.RFC3339), s.timezone)
}

// Expression returns the whitespace-normalized cron expression as
// supplied: token spelling, case and descriptors are preserved
// ("@daily" stays "@daily", "mon" stays "mon"). Semantic normalization
// lives only in Canonical.
func (s *Schedule) Expression() string {
	s.mustValid()
	return s.expression
}

// Timezone returns the canonical catalog timezone name; it is never
// empty.
func (s *Schedule) Timezone() string {
	s.mustValid()
	return s.timezone
}

// Location returns the runtime location for the schedule's canonical
// timezone, as loaded at Parse time.
func (s *Schedule) Location() *time.Location {
	s.mustValid()
	return s.location
}

// String returns "<expression> @ <timezone>", the same form
// MarshalText produces, for diagnostics and text storage. A schedule
// with non-default fold or gap policies or a seconds field appends
// them, for example
// "30 2 * * * @ America/New_York fold=second gap=shift-forward" or
// "15 30 2 * * * @ America/New_York seconds=true". String is total
// on a *Schedule: a nil or zero receiver returns
// "wallcron: invalid schedule", which does not parse back, so
// logging a missing schedule pointer never panics and never looks
// like a real one. A Schedule value does not implement fmt.Stringer
// (the receiver is a pointer, so nil stays total), so fmt on a bare
// value prints struct internals; log the pointer or the String
// result.
func (s *Schedule) String() string {
	if s.IsZero() {
		return "wallcron: invalid schedule"
	}
	return s.expression + " @ " + s.timezone + s.options.textSuffix()
}

// Equal reports whether two schedules have the same canonical form:
// the same reduced calendar predicate, seconds value set, canonical
// timezone name, fold mode and gap policy. Equal schedules occur identically under the same runtime
// timezone rules; the converse is false (see Canonical). Equal is
// total and an equivalence over invalid schedules too: two nil or
// zero schedules are Equal, and an invalid schedule is never Equal to
// a valid one, so a valid receiver's Equal(nil) returns false.
func (s *Schedule) Equal(other *Schedule) bool {
	if s.IsZero() || other.IsZero() {
		return s.IsZero() && other.IsZero()
	}
	return s.canonical == other.canonical
}
