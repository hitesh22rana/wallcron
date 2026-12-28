package wallcron

import (
	"bytes"
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Schedule serializes as its expression, timezone and any non-default
// fold or gap policies, the storage form ParseWithOptions accepts,
// never as the canonical identity form: MarshalJSON produces
// {"expression":"...","timezone":"..."} plus "fold" and "gap" fields
// when the policies are not the defaults, and MarshalText produces
// "<expression> @ <timezone>" plus " fold=..." and " gap=..." suffixes
// likewise. A default schedule keeps the plain expression-plus-
// timezone form exactly. Loading goes through ParseWithOptions, so
// expression spelling and descriptors are preserved, timezone aliases
// and letter case canonicalize, and impossible schedules round-trip
// because Parse never checks occurrence. A listed timezone the
// runtime cannot load fails loading with ErrTimezoneUnavailable,
// exactly as Parse does.

var (
	_ json.Marshaler           = Schedule{}
	_ json.Unmarshaler         = (*Schedule)(nil)
	_ encoding.TextMarshaler   = Schedule{}
	_ encoding.TextUnmarshaler = (*Schedule)(nil)
)

// Serialized policy field and suffix names.
const (
	foldField = "fold"
	gapField  = "gap"
)

// scheduleJSON is the MarshalJSON wire form. Field order is the
// marshaled order: expression, timezone, then fold and gap when the
// policies are not the defaults.
type scheduleJSON struct {
	Expression string `json:"expression"`
	Timezone   string `json:"timezone"`
	Fold       string `json:"fold,omitempty"`
	Gap        string `json:"gap,omitempty"`
}

// MarshalJSON returns {"expression":"...","timezone":"..."} plus
// "fold" and "gap" fields when the policies are not the defaults, with
// the preserved expression spelling and the canonical timezone name. The
// value receiver means a Schedule stored by value in a struct or map
// marshals the same as a *Schedule; a nil *Schedule marshals as JSON
// null through encoding/json, and a zero Schedule panics, like every
// other use of the zero value. Calling MarshalJSON directly on a nil
// *Schedule panics on the value-receiver dereference.
func (s Schedule) MarshalJSON() ([]byte, error) { //nolint:gocritic // value receiver so by-value storage marshals too
	s.mustValid()
	wire := scheduleJSON{Expression: s.expression, Timezone: s.timezone}
	if s.options.Fold != FoldDefault {
		wire.Fold = s.options.Fold.String()
	}
	if s.options.Gap != GapSkip {
		wire.Gap = s.options.Gap.String()
	}
	return json.Marshal(wire)
}

// UnmarshalJSON loads the MarshalJSON form through ParseWithOptions.
// Decoding is strict: the input must be one JSON object with the
// expression and timezone fields and optionally fold and gap fields,
// each once, spelled exactly, with string values (policy names as
// FoldPolicy.String and GapPolicy.String render them) and nothing
// after the object. Structural problems
// wrap ErrInvalidSchedule; a malformed expression, unknown timezone
// or unavailable runtime timezone data wraps the same sentinel Parse
// returns. A failed load leaves the receiver unchanged. Unlike every
// other method, UnmarshalJSON accepts a zero receiver, since loading
// is how a zero Schedule becomes valid; a nil receiver is an error.
func (s *Schedule) UnmarshalJSON(data []byte) error {
	if s == nil {
		return fmt.Errorf("%w: cannot unmarshal into a nil Schedule", ErrInvalidSchedule)
	}
	expression, timezone, options, err := decodeScheduleJSON(data)
	if err != nil {
		return err
	}
	return s.load(expression, timezone, options)
}

// MarshalText returns "<expression> @ <timezone>" plus any
// non-default policy suffixes, the same form String returns, with the
// preserved expression spelling and the canonical timezone name, for
// config values, flags and other text
// storage. The value receiver means a Schedule marshals the same
// stored by value or by pointer; a zero Schedule panics, like every
// other use of the zero value. Calling MarshalText directly on a nil
// *Schedule panics on the value-receiver dereference.
func (s Schedule) MarshalText() ([]byte, error) { //nolint:gocritic // value receiver so by-value storage marshals too
	s.mustValid()
	return []byte(s.String()), nil
}

// UnmarshalText loads the MarshalText form through ParseWithOptions:
// an expression, the exact separator " @ ", a timezone, and optionally
// " fold=<name>" and " gap=<name>" suffixes in any order, each at most
// once. Structural
// problems wrap ErrInvalidSchedule; a malformed expression, unknown
// timezone or unavailable runtime timezone data wraps the same
// sentinel Parse returns. A failed load leaves the receiver
// unchanged. Unlike every other method, UnmarshalText accepts a
// zero receiver, since loading is how a zero Schedule becomes valid;
// a nil receiver is an error.
func (s *Schedule) UnmarshalText(text []byte) error {
	if s == nil {
		return fmt.Errorf("%w: cannot unmarshal into a nil Schedule", ErrInvalidSchedule)
	}
	// The timezone contains no spaces, so the last separator splits
	// expression from timezone even for a descriptor such as
	// "@daily @ UTC"; an expression carrying its own " @ " lands in
	// the expression half and Parse rejects it.
	separator := strings.LastIndex(string(text), " @ ")
	if separator < 0 {
		return fmt.Errorf("%w: serialized schedule has no \" @ \" separator", ErrInvalidSchedule)
	}
	rest := strings.Fields(string(text[separator+len(" @ "):]))
	if len(rest) == 0 {
		return fmt.Errorf("%w: serialized schedule needs a non-empty expression and timezone", ErrInvalidSchedule)
	}
	options, err := parsePolicySuffixes(rest[1:])
	if err != nil {
		return err
	}
	return s.load(string(text[:separator]), rest[0], options)
}

// load parses a serialized expression/timezone pair into the
// receiver, replacing it only on success. Empty or whitespace-only
// fields are a structural problem, not Parse input: the serialized
// form always carries both, so a blanked timezone does not fall
// back to UTC here. Padding around a real value normalizes through
// Parse, like any other Parse input.
func (s *Schedule) load(expression, timezone string, options Options) error {
	if strings.TrimSpace(expression) == "" || strings.TrimSpace(timezone) == "" {
		return fmt.Errorf("%w: serialized schedule needs a non-empty expression and timezone", ErrInvalidSchedule)
	}
	parsed, err := ParseWithOptions(expression, timezone, options)
	if err != nil {
		return err
	}
	*s = *parsed
	return nil
}

// decodeScheduleJSON strictly decodes the MarshalJSON form.
// encoding/json alone accepts duplicate keys (last wins) and
// case-variant keys (matched case-insensitively), either of which
// can silently change which schedule a stored document means, so the
// token stream is checked directly: one object, the expression and
// timezone keys plus optional fold and gap keys, each once and
// spelled exactly, with string values and nothing after the object.
// An unknown policy name is structural, like an unknown field.
func decodeScheduleJSON(data []byte) (expression, timezone string, options Options, err error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return "", "", Options{}, fmt.Errorf("%w: %v", ErrInvalidSchedule, err) //nolint:errorlint // exactly one sentinel is the contract
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return "", "", Options{}, fmt.Errorf("%w: serialized schedule must be a JSON object", ErrInvalidSchedule)
	}
	var expressionPtr, timezonePtr, foldPtr, gapPtr *string
	for decoder.More() {
		keyToken, tokenErr := decoder.Token()
		if tokenErr != nil {
			return "", "", Options{}, fmt.Errorf("%w: %v", ErrInvalidSchedule, tokenErr) //nolint:errorlint // exactly one sentinel is the contract
		}
		// The decoder guarantees object keys are strings.
		key := keyToken.(string) //nolint:errcheck,forcetypeassert // encoding/json object keys are always strings
		// Key problems are reported before value problems, so an
		// unknown field is named as unknown whatever its value is.
		if fieldErr := checkScheduleField(key, expressionPtr, timezonePtr, foldPtr, gapPtr); fieldErr != nil {
			return "", "", Options{}, fieldErr
		}
		valueToken, tokenErr := decoder.Token()
		if tokenErr != nil {
			return "", "", Options{}, fmt.Errorf("%w: %v", ErrInvalidSchedule, tokenErr) //nolint:errorlint // exactly one sentinel is the contract
		}
		value, ok := valueToken.(string)
		if !ok {
			return "", "", Options{}, fmt.Errorf("%w: field %q must be a string", ErrInvalidSchedule, key)
		}
		switch key {
		case "expression":
			expressionPtr = &value
		case "timezone":
			timezonePtr = &value
		case foldField:
			foldPtr = &value
		default: // "gap", the only other key checkScheduleField accepts.
			gapPtr = &value
		}
	}
	return finishScheduleJSON(decoder, expressionPtr, timezonePtr, foldPtr, gapPtr)
}

// finishScheduleJSON verifies the object actually closes with nothing
// after it, the required fields are present, and the optional policy
// names resolve.
func finishScheduleJSON(decoder *json.Decoder, expressionPtr, timezonePtr, foldPtr, gapPtr *string) (expression, timezone string, options Options, err error) {
	// The closing brace must actually be there: More returning
	// false does not guarantee it on every Go version, since it
	// also returns false at EOF after a complete final value, so a
	// truncated object would otherwise load. Nothing may follow it.
	closing, closingErr := decoder.Token()
	_, trailingErr := decoder.Token()
	if closingErr != nil || closing != json.Delim('}') || !errors.Is(trailingErr, io.EOF) {
		return "", "", Options{}, fmt.Errorf("%w: serialized schedule must be one complete JSON object with nothing after it", ErrInvalidSchedule)
	}
	if expressionPtr == nil || timezonePtr == nil {
		return "", "", Options{}, fmt.Errorf("%w: serialized schedule needs expression and timezone fields", ErrInvalidSchedule)
	}
	options, err = resolveSerializedPolicies(foldPtr, gapPtr)
	if err != nil {
		return "", "", Options{}, err
	}
	return *expressionPtr, *timezonePtr, options, nil
}

// resolveSerializedPolicies resolves the optional serialized policy
// names; an unknown name is structural.
func resolveSerializedPolicies(foldPtr, gapPtr *string) (Options, error) {
	var options Options
	if foldPtr != nil {
		fold, ok := parseFoldPolicy(*foldPtr)
		if !ok {
			return Options{}, fmt.Errorf("%w: unknown fold policy %q", ErrInvalidSchedule, *foldPtr)
		}
		options.Fold = fold
	}
	if gapPtr != nil {
		gap, ok := parseGapPolicy(*gapPtr)
		if !ok {
			return Options{}, fmt.Errorf("%w: unknown gap policy %q", ErrInvalidSchedule, *gapPtr)
		}
		options.Gap = gap
	}
	return options, nil
}

// checkScheduleField rejects an unknown or duplicate serialized
// field name. A field already decoded has a non-nil pointer.
func checkScheduleField(key string, expression, timezone, fold, gap *string) error {
	var seen *string
	switch key {
	case "expression":
		seen = expression
	case "timezone":
		seen = timezone
	case foldField:
		seen = fold
	case gapField:
		seen = gap
	default:
		return fmt.Errorf("%w: unknown field %q", ErrInvalidSchedule, key)
	}
	if seen != nil {
		return fmt.Errorf("%w: duplicate field %q", ErrInvalidSchedule, key)
	}
	return nil
}

// parsePolicySuffixes parses the optional "fold=<name>" and
// "gap=<name>" tokens after the timezone in the text form, each at
// most once. Anything else is structural: the timezone contains no
// spaces, so a stray token cannot be part of it.
func parsePolicySuffixes(tokens []string) (Options, error) {
	var options Options
	seenFold, seenGap := false, false
	for _, token := range tokens {
		name, value, found := strings.Cut(token, "=")
		if !found {
			return Options{}, fmt.Errorf("%w: unknown serialized schedule suffix %q", ErrInvalidSchedule, token)
		}
		switch name {
		case foldField:
			if seenFold {
				return Options{}, fmt.Errorf("%w: duplicate fold policy suffix", ErrInvalidSchedule)
			}
			seenFold = true
			fold, ok := parseFoldPolicy(value)
			if !ok {
				return Options{}, fmt.Errorf("%w: unknown fold policy %q", ErrInvalidSchedule, value)
			}
			options.Fold = fold
		case gapField:
			if seenGap {
				return Options{}, fmt.Errorf("%w: duplicate gap policy suffix", ErrInvalidSchedule)
			}
			seenGap = true
			gap, ok := parseGapPolicy(value)
			if !ok {
				return Options{}, fmt.Errorf("%w: unknown gap policy %q", ErrInvalidSchedule, value)
			}
			options.Gap = gap
		default:
			return Options{}, fmt.Errorf("%w: unknown serialized schedule suffix %q", ErrInvalidSchedule, token)
		}
	}
	return options, nil
}
