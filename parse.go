package wallcron

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// parseField validates one cron field token by token, mirroring the
// reference parser, and expands it to its sorted value set. Validating
// here keeps extra syntax other cron parsers accept ("?", "+5", empty
// list items, "*-5", unbounded steps) out of the stored contract.
func parseField(field string, spec fieldSpec) (parsedField, error) {
	seen := make(map[int]bool)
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

		var low, high int
		switch {
		case rangePart == "*":
			low, high = spec.min, spec.max
		case strings.Contains(rangePart, "-"):
			lowToken, highToken, _ := strings.Cut(rangePart, "-")
			parsedLow, err := parseFieldValue(lowToken, spec)
			if err != nil {
				return parsedField{}, err
			}
			parsedHigh, err := parseFieldValue(highToken, spec)
			if err != nil {
				return parsedField{}, err
			}
			if parsedLow > parsedHigh {
				return parsedField{}, fmt.Errorf("beginning of range (%d) beyond end of range (%d) in %s field %q", parsedLow, parsedHigh, spec.name, field)
			}
			low, high = parsedLow, parsedHigh
		default:
			value, err := parseFieldValue(rangePart, spec)
			if err != nil {
				return parsedField{}, err
			}
			low = value
			// "2/3" means every 3 starting at 2, as in standard cron.
			// The step runs over canonical values up to spec.max, so
			// day-of-week "7/2" starts at Sunday and means the same
			// as "SUN/2" and "0/2", and existing forms keep their
			// meaning: "1/2" is Monday/Wednesday/Friday and "5/2"
			// is Friday alone, with no Sunday appearing from the
			// alias value 7. A stepped range, by contrast, steps
			// positionally through its endpoints: "5-7/2" is
			// Friday and Sunday, "1-7/2" adds Sunday to "1/2".
			high = value
			if hasStep {
				low = canonicalFieldValue(value, spec)
				high = spec.max
			}
		}
		for value := low; value <= high; value += step {
			seen[canonicalFieldValue(value, spec)] = true
		}
	}

	values := make([]int, 0, len(seen))
	var mask uint64
	for value := range seen {
		values = append(values, value)
		mask |= 1 << uint(value)
	}
	sort.Ints(values)
	return parsedField{values: values, mask: mask, star: star}, nil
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
