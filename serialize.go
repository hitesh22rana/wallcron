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

// Schedule serializes as its expression and timezone, the storage
// pair Parse accepts, never as the canonical identity form:
// MarshalJSON produces {"expression":"...","timezone":"..."} and
// MarshalText produces "<expression> @ <timezone>". Loading goes
// through Parse, so expression spelling and descriptors are
// preserved, timezone aliases and letter case canonicalize, and
// impossible schedules round-trip because Parse never checks
// occurrence. A listed timezone the runtime cannot load fails
// loading with ErrTimezoneUnavailable, exactly as Parse does.

var (
	_ json.Marshaler           = Schedule{}
	_ json.Unmarshaler         = (*Schedule)(nil)
	_ encoding.TextMarshaler   = Schedule{}
	_ encoding.TextUnmarshaler = (*Schedule)(nil)
)

// scheduleJSON is the MarshalJSON wire form. Field order is the
// marshaled order: expression first, then timezone.
type scheduleJSON struct {
	Expression string `json:"expression"`
	Timezone   string `json:"timezone"`
}

// MarshalJSON returns {"expression":"...","timezone":"..."} with the
// preserved expression spelling and the canonical timezone name. The
// value receiver means a Schedule stored by value in a struct or map
// marshals the same as a *Schedule; a nil *Schedule marshals as JSON
// null through encoding/json, and a zero Schedule panics, like every
// other use of the zero value. Calling MarshalJSON directly on a nil
// *Schedule panics on the value-receiver dereference.
func (s Schedule) MarshalJSON() ([]byte, error) { //nolint:gocritic // value receiver so by-value storage marshals too
	s.mustValid()
	return json.Marshal(scheduleJSON{Expression: s.expression, Timezone: s.timezone})
}

// UnmarshalJSON loads the MarshalJSON form through Parse. Decoding is
// strict: the input must be one JSON object with exactly the
// expression and timezone fields, each once, spelled exactly, with
// string values and nothing after the object. Structural problems
// wrap ErrInvalidSchedule; a malformed expression, unknown timezone
// or unavailable runtime timezone data wraps the same sentinel Parse
// returns. A failed load leaves the receiver unchanged. Unlike every
// other method, UnmarshalJSON accepts a zero receiver, since loading
// is how a zero Schedule becomes valid; a nil receiver is an error.
func (s *Schedule) UnmarshalJSON(data []byte) error {
	if s == nil {
		return fmt.Errorf("%w: cannot unmarshal into a nil Schedule", ErrInvalidSchedule)
	}
	expression, timezone, err := decodeScheduleJSON(data)
	if err != nil {
		return err
	}
	return s.load(expression, timezone)
}

// MarshalText returns "<expression> @ <timezone>", the same form
// String returns, with the preserved expression spelling and the
// canonical timezone name, for config values, flags and other text
// storage. The value receiver means a Schedule marshals the same
// stored by value or by pointer; a zero Schedule panics, like every
// other use of the zero value. Calling MarshalText directly on a nil
// *Schedule panics on the value-receiver dereference.
func (s Schedule) MarshalText() ([]byte, error) { //nolint:gocritic // value receiver so by-value storage marshals too
	s.mustValid()
	return []byte(s.expression + " @ " + s.timezone), nil
}

// UnmarshalText loads the MarshalText form through Parse: an
// expression, the exact separator " @ ", and a timezone. Structural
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
	return s.load(string(text[:separator]), string(text[separator+len(" @ "):]))
}

// load parses a serialized expression/timezone pair into the
// receiver, replacing it only on success. Empty or whitespace-only
// fields are a structural problem, not Parse input: the serialized
// form always carries both, so a blanked timezone does not fall
// back to UTC here. Padding around a real value normalizes through
// Parse, like any other Parse input.
func (s *Schedule) load(expression, timezone string) error {
	if strings.TrimSpace(expression) == "" || strings.TrimSpace(timezone) == "" {
		return fmt.Errorf("%w: serialized schedule needs a non-empty expression and timezone", ErrInvalidSchedule)
	}
	parsed, err := Parse(expression, timezone)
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
// token stream is checked directly: one object, exactly the
// expression and timezone keys, each once and spelled exactly, with
// string values and nothing after the object.
func decodeScheduleJSON(data []byte) (expression, timezone string, err error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrInvalidSchedule, err) //nolint:errorlint // exactly one sentinel is the contract
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return "", "", fmt.Errorf("%w: serialized schedule must be a JSON object", ErrInvalidSchedule)
	}
	var expressionPtr, timezonePtr *string
	for decoder.More() {
		keyToken, tokenErr := decoder.Token()
		if tokenErr != nil {
			return "", "", fmt.Errorf("%w: %v", ErrInvalidSchedule, tokenErr) //nolint:errorlint // exactly one sentinel is the contract
		}
		// The decoder guarantees object keys are strings.
		key := keyToken.(string) //nolint:errcheck,forcetypeassert // encoding/json object keys are always strings
		// Key problems are reported before value problems, so an
		// unknown field is named as unknown whatever its value is.
		if fieldErr := checkScheduleField(key, expressionPtr, timezonePtr); fieldErr != nil {
			return "", "", fieldErr
		}
		valueToken, tokenErr := decoder.Token()
		if tokenErr != nil {
			return "", "", fmt.Errorf("%w: %v", ErrInvalidSchedule, tokenErr) //nolint:errorlint // exactly one sentinel is the contract
		}
		value, ok := valueToken.(string)
		if !ok {
			return "", "", fmt.Errorf("%w: field %q must be a string", ErrInvalidSchedule, key)
		}
		if key == "expression" {
			expressionPtr = &value
		} else {
			timezonePtr = &value
		}
	}
	// The closing brace must actually be there: More returning
	// false does not guarantee it on every Go version, since it
	// also returns false at EOF after a complete final value, so a
	// truncated object would otherwise load. Nothing may follow it.
	closing, closingErr := decoder.Token()
	_, trailingErr := decoder.Token()
	if closingErr != nil || closing != json.Delim('}') || !errors.Is(trailingErr, io.EOF) {
		return "", "", fmt.Errorf("%w: serialized schedule must be one complete JSON object with nothing after it", ErrInvalidSchedule)
	}
	if expressionPtr == nil || timezonePtr == nil {
		return "", "", fmt.Errorf("%w: serialized schedule needs expression and timezone fields", ErrInvalidSchedule)
	}
	return *expressionPtr, *timezonePtr, nil
}

// checkScheduleField rejects an unknown or duplicate serialized
// field name. A field already decoded has a non-nil pointer.
func checkScheduleField(key string, expression, timezone *string) error {
	switch key {
	case "expression":
		if expression != nil {
			return fmt.Errorf("%w: duplicate field %q", ErrInvalidSchedule, key)
		}
	case "timezone":
		if timezone != nil {
			return fmt.Errorf("%w: duplicate field %q", ErrInvalidSchedule, key)
		}
	default:
		return fmt.Errorf("%w: unknown field %q", ErrInvalidSchedule, key)
	}
	return nil
}
