package wallcron

import (
	"fmt"
	"math/bits"
	"strconv"
	"strings"
)

// parseField validates one cron field token by token and expands it
// to its sorted value set. Validating here keeps extra syntax other
// cron parsers accept ("?", "+5", empty list items, "*-5", unbounded
// steps) out of the stored contract.
func parseField(field string, spec fieldSpec) (parsedField, error) {
	var mask uint64
	star := strings.HasPrefix(field, "*")
	for _, item := range strings.Split(field, ",") {
		if item == "" {
			return parsedField{}, fmt.Errorf("empty item in %s field %q", spec.name, field)
		}
		rangePart, stepPart, hasStep := strings.Cut(item, "/")
		step := 1
		if hasStep {
			parsedStep, err := parseStep(stepPart)
			if err != nil {
				return parsedField{}, fmt.Errorf("invalid step in %s field %q: %w", spec.name, field, err)
			}
			step = parsedStep
		}

		low, high, err := parseRange(rangePart, field, spec, hasStep)
		if err != nil {
			return parsedField{}, err
		}
		for value := low; value <= high; value += step {
			mask |= 1 << uint(canonicalFieldValue(value, spec))
		}
	}

	values := make([]int, 0, bits.OnesCount64(mask))
	for remaining := mask; remaining != 0; remaining &= remaining - 1 {
		values = append(values, bits.TrailingZeros64(remaining))
	}
	return parsedField{values: values, mask: mask, star: star}, nil
}

func parseRange(token, field string, spec fieldSpec, hasStep bool) (low, high int, err error) {
	if token == "*" {
		return spec.min, spec.max, nil
	}
	start, end, ranged := strings.Cut(token, "-")
	low, err = parseFieldValue(start, spec)
	if err != nil {
		return 0, 0, err
	}
	if !ranged {
		if hasStep {
			// A single stepped value starts at its canonical value (7/2 is SUN/2).
			return canonicalFieldValue(low, spec), spec.max, nil
		}
		return low, low, nil
	}

	// Range endpoints stay positional so 5-7/2 includes Friday and Sunday.
	high, err = parseFieldValue(end, spec)
	if err != nil {
		return 0, 0, err
	}
	if low > high {
		return 0, 0, fmt.Errorf("beginning of range (%d) beyond end of range (%d) in %s field %q", low, high, spec.name, field)
	}
	return low, high, nil
}

// canonicalFieldValue maps an accepted input value to the value stored
// in the field's set: day-of-week 7 becomes Sunday 0, every other value
// is itself.
func canonicalFieldValue(value int, spec fieldSpec) int {
	if canonical, ok := spec.aliases[value]; ok {
		return canonical
	}
	return value
}

// parseFieldValue parses a single unsigned number or field name within
// the field's input bounds (day-of-week accepts 7 as well as 0-6 and
// SUN-SAT; the alias is canonicalized during expansion, not here, so
// range endpoints keep their positional order). Signed numbers, "?"
// and names in numeric fields are rejected.
func parseFieldValue(token string, spec fieldSpec) (int, error) {
	if spec.names != nil {
		if value, ok := spec.names[strings.ToLower(token)]; ok {
			return value, nil
		}
	}
	if !isDigits(token) {
		return 0, fmt.Errorf("invalid %s value %q", spec.name, token)
	}
	value, err := strconv.Atoi(token)
	if err != nil || value < spec.min || value > spec.inputMax {
		return 0, fmt.Errorf("%s value %q out of range (%d-%d)", spec.name, token, spec.min, spec.inputMax)
	}
	return value, nil
}

func parseStep(token string) (int, error) {
	if !isDigits(token) {
		return 0, fmt.Errorf("step %q is not a positive number", token)
	}
	// Compare on the zero-stripped form so long digit strings cannot
	// overflow before the bound is checked.
	trimmed := strings.TrimLeft(token, "0")
	if trimmed == "" {
		return 0, fmt.Errorf("step of range should be a positive number")
	}
	if len(trimmed) > len(strconv.Itoa(MaxStep)) {
		return 0, fmt.Errorf("step %q exceeds %d", token, MaxStep)
	}
	step, err := strconv.Atoi(trimmed)
	if err != nil || step > MaxStep {
		return 0, fmt.Errorf("step %q exceeds %d", token, MaxStep)
	}
	return step, nil
}

func isDigits(token string) bool {
	if token == "" {
		return false
	}
	for _, r := range token {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
