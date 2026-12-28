package wallcron

import (
	"fmt"
	"time"
)

// FoldPolicy selects which instant or instants of an ambiguous
// wall-clock time (a fall-back fold, where the same local time occurs
// more than once) are occurrences of a schedule.
type FoldPolicy int

const (
	// FoldDefault is the star-bit rule: both instants when the second,
	// minute or hour field carries the star bit, the first instant
	// only when all three are fixed (a five-field schedule's second
	// is fixed at zero). It is the zero value and the behavior
	// of Parse.
	FoldDefault FoldPolicy = iota
	// FoldFirst makes only the first (earliest) instant of an
	// ambiguous wall time an occurrence, whatever the fields say.
	FoldFirst
	// FoldSecond makes only the second instant of an ambiguous wall
	// time an occurrence. A wall time that occurs once is unaffected.
	FoldSecond
	// FoldBoth makes every instant of an ambiguous wall time an
	// occurrence, whatever the fields say.
	FoldBoth
)

// String returns the serialized name of the policy: "default",
// "first", "second" or "both". An out-of-range value renders as
// "FoldPolicy(n)".
func (p FoldPolicy) String() string {
	switch p {
	case FoldDefault:
		return "default"
	case FoldFirst:
		return "first"
	case FoldSecond:
		return "second"
	case FoldBoth:
		return "both"
	default:
		return fmt.Sprintf("FoldPolicy(%d)", int(p))
	}
}

// GapPolicy selects what happens to a wall-clock time that does not
// exist because clocks spring forward over it (a daylight-saving
// gap, up to a whole skipped day).
type GapPolicy int

const (
	// GapSkip makes a nonexistent wall time not an occurrence that
	// day. It is the zero value and the behavior of Parse.
	GapSkip GapPolicy = iota
	// GapShiftForward moves a nonexistent wall time forward by the
	// length of the gap: 02:30 in a one-hour gap occurs at 03:30
	// local time after the transition, preserving how far into the
	// gap the wall time fell. A wall time on a fully skipped day
	// occurs at the same local time the next day.
	GapShiftForward
	// GapShiftBackward moves a nonexistent wall time backward by the
	// length of the gap: 02:30 in a one-hour gap occurs at 01:30
	// local time before the transition. A wall time on a fully
	// skipped day occurs at the same local time the previous day.
	GapShiftBackward
)

// String returns the serialized name of the policy: "skip",
// "shift-forward" or "shift-backward". An out-of-range value renders
// as "GapPolicy(n)".
func (p GapPolicy) String() string {
	switch p {
	case GapSkip:
		return "skip"
	case GapShiftForward:
		return "shift-forward"
	case GapShiftBackward:
		return "shift-backward"
	default:
		return fmt.Sprintf("GapPolicy(%d)", int(p))
	}
}

// Options carries the fold and gap policies of a schedule and the
// seconds-field opt-in. The zero Options is exactly the behavior of
// Parse: FoldDefault, GapSkip and the five-field grammar. Construct
// Options with field names, not positionally: minor releases may
// append fields, always opt-in with a zero value that preserves
// current behavior, existing fields keep their order, type and
// tags, no unexported fields are added, and Options stays
// comparable. That evolution is source-compatible only: appending
// a field necessarily changes the underlying type, and
// reflect.DeepEqual, reflection, fmt output, direct encoding of an
// Options value, and reliance on its exact structural identity,
// including assignment or conversion to or from an independently
// declared matching struct type, are not promised, and a direct
// encoding is not a storage form; store the marshaled Schedule, or
// Expression, Timezone and Options as Go values reparsed with
// ParseWithOptions.
type Options struct {
	Fold FoldPolicy
	Gap  GapPolicy
	// Seconds opts into the six-field grammar with a leading seconds
	// field (second minute hour day-of-month month day-of-week)
	// through ParseWithOptions. Parse never accepts six fields, and
	// ParseWithOptions without Seconds does not either, so a
	// six-field expression is only ever accepted where the caller
	// asked for it. A descriptor with Seconds fires at second zero.
	// The seconds value set joins the canonical identity when it is
	// not exactly {0}. A {0} set carries no seconds token, but a star
	// second field whose set is {0} (for example "*/60") can still
	// separate the identity through the effective fold behavior,
	// exactly like a star minute or hour field: under FoldDefault
	// outside UTC, with fixed minute and hour fields, it fires at
	// both fold instants where the five-field schedule fires only at
	// the first. Seconds round-trips through serialization, so a
	// seconds schedule never silently loads as a five-field one.
	Seconds bool
}

// validate reports ErrInvalidOptions for an out-of-range policy value.
func (o Options) validate() error {
	if o.Fold < FoldDefault || o.Fold > FoldBoth {
		return fmt.Errorf("%w: unknown fold policy %d", ErrInvalidOptions, int(o.Fold))
	}
	if o.Gap < GapSkip || o.Gap > GapShiftBackward {
		return fmt.Errorf("%w: unknown gap policy %d", ErrInvalidOptions, int(o.Gap))
	}
	return nil
}

// ParseWithOptions is Parse with explicit fold and gap policies and
// the optional seconds field (Options.Seconds). The policies and the
// seconds opt-in are part of the schedule: they decide Next, Prev,
// NextN, Between and Matches, the effective policies and the seconds
// value set join the canonical identity (see CanonicalWithOptions),
// and they round-trip through MarshalJSON and MarshalText. An
// out-of-range policy value fails with ErrInvalidOptions, checked
// before the expression and timezone.
func ParseWithOptions(expression, timezone string, options Options) (*Schedule, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	normalized, parsed, err := parseExpression(expression, options.Seconds)
	if err != nil {
		return nil, err
	}
	zone, location, err := resolveTimezone(timezone)
	if err != nil {
		return nil, err
	}
	return &Schedule{
		expression: normalized,
		canonical:  canonicalString(parsed, zone, options),
		timezone:   zone,
		location:   location,
		fields:     parsed,
		options:    options,
		selection:  options.selection(parsed),
	}, nil
}

// Options returns the fold and gap policies and the seconds opt-in
// the schedule was parsed with, as supplied: an explicit FoldFirst
// on a fixed-field schedule reports FoldFirst even though it fires
// like FoldDefault there.
// Storing Expression, Timezone and Options and re-parsing with
// ParseWithOptions reproduces the schedule exactly.
func (s *Schedule) Options() Options {
	s.mustValid()
	return s.options
}

// NextAfterWithOptions is NextAfter with explicit fold and gap
// policies: it parses with ParseWithOptions and returns the first
// occurrence strictly after after, in UTC, or ErrNoOccurrence.
func NextAfterWithOptions(expression, timezone string, options Options, after time.Time) (time.Time, error) {
	schedule, err := ParseWithOptions(expression, timezone, options)
	if err != nil {
		return time.Time{}, err
	}
	next := schedule.Next(after)
	if next.IsZero() {
		return time.Time{}, schedule.noOccurrenceError(after)
	}
	return next, nil
}

// PrevBeforeWithOptions is PrevBefore with explicit fold and gap
// policies: it parses with ParseWithOptions and returns the last
// occurrence strictly before before, in UTC, or ErrNoOccurrence.
func PrevBeforeWithOptions(expression, timezone string, options Options, before time.Time) (time.Time, error) {
	schedule, err := ParseWithOptions(expression, timezone, options)
	if err != nil {
		return time.Time{}, err
	}
	prev := schedule.Prev(before)
	if prev.IsZero() {
		return time.Time{}, schedule.noPrevOccurrenceError(before)
	}
	return prev, nil
}

// foldSelection is the effective fold behavior of a schedule after
// resolving FoldDefault against the second, minute and hour star bits.
type foldSelection int

const (
	foldFirstOnly foldSelection = iota
	foldSecondOnly
	foldEvery
)

// selection resolves the fold policy against the fields: an explicit
// policy wins, FoldDefault follows the star-bit rule.
func (o Options) selection(fields []parsedField) foldSelection {
	switch o.Fold {
	case FoldFirst:
		return foldFirstOnly
	case FoldSecond:
		return foldSecondOnly
	case FoldBoth:
		return foldEvery
	case FoldDefault:
		if firesBothFolds(fields) {
			return foldEvery
		}
		return foldFirstOnly
	}
	// Out-of-range values are rejected by validate at construction;
	// treat any that reach here as FoldDefault.
	if firesBothFolds(fields) {
		return foldEvery
	}
	return foldFirstOnly
}

// textSuffix renders the non-default policies and the seconds opt-in
// for the text form, in fold, gap, seconds order, each preceded by a
// space. Default options render nothing, so a default schedule keeps
// the plain "<expression> @ <timezone>" form.
func (o Options) textSuffix() string {
	suffix := ""
	if o.Fold != FoldDefault {
		suffix += " fold=" + o.Fold.String()
	}
	if o.Gap != GapSkip {
		suffix += " gap=" + o.Gap.String()
	}
	if o.Seconds {
		suffix += " seconds=true"
	}
	return suffix
}

// parseFoldPolicy resolves a serialized fold policy name.
func parseFoldPolicy(name string) (FoldPolicy, bool) {
	switch name {
	case "default":
		return FoldDefault, true
	case "first":
		return FoldFirst, true
	case "second":
		return FoldSecond, true
	case "both":
		return FoldBoth, true
	default:
		return FoldDefault, false
	}
}

// parseGapPolicy resolves a serialized gap policy name.
func parseGapPolicy(name string) (GapPolicy, bool) {
	switch name {
	case "skip":
		return GapSkip, true
	case "shift-forward":
		return GapShiftForward, true
	case "shift-backward":
		return GapShiftBackward, true
	default:
		return GapSkip, false
	}
}
