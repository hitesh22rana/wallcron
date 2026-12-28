package wallcron

import "errors"

// Sentinel errors. Every error returned by this package wraps exactly
// one of these, with a specific message after it; test with errors.Is.
var (
	// ErrInvalidExpression reports a malformed cron expression:
	// grammar, field values, steps or the normalized length limit.
	ErrInvalidExpression = errors.New("wallcron: invalid expression")
	// ErrInvalidTimezone reports a timezone name outside the catalog,
	// including host-dependent names and names the runtime could load
	// but the catalog does not know.
	ErrInvalidTimezone = errors.New("wallcron: invalid timezone")
	// ErrTimezoneUnavailable reports a catalog timezone whose rules the
	// runtime timezone database cannot load. Importing time/tzdata in
	// the binary aids availability; it does not pin the rules.
	ErrTimezoneUnavailable = errors.New("wallcron: timezone data unavailable")
	// ErrNoOccurrence reports that no occurrence was found within the
	// search horizon under the timezone rules available at runtime. It
	// is not a proof of permanent impossibility for timezone-dependent
	// schedules: a calendar-impossible date (February 30) never occurs,
	// while an all-gap wall time is rule-dependent. Same sentinel,
	// different cause.
	ErrNoOccurrence = errors.New("wallcron: no occurrence")
	// ErrInvalidSchedule reports a malformed serialized schedule:
	// the JSON or text structure itself, as opposed to a malformed
	// expression or timezone inside it, which wrap
	// ErrInvalidExpression or ErrInvalidTimezone. It also reports
	// use of a nil or zero Schedule where the signature can return
	// an error: ValidateAt on a nil or zero receiver, MarshalJSON
	// and MarshalText on a zero Schedule, and unmarshaling into a
	// nil *Schedule receiver.
	ErrInvalidSchedule = errors.New("wallcron: invalid schedule")
	// ErrInvalidOptions reports an out-of-range FoldPolicy or
	// GapPolicy value passed to ParseWithOptions,
	// CanonicalWithOptions, NextAfterWithOptions or
	// PrevBeforeWithOptions.
	ErrInvalidOptions = errors.New("wallcron: invalid options")
)
