package wallcron_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

type semanticsFile struct {
	SchemaVersion    int             `json:"schemaVersion"`
	CanonicalVersion string          `json:"canonicalVersion"`
	CatalogVersion   string          `json:"catalogVersion"`
	Notes            []string        `json:"notes"`
	Cases            []semanticsCase `json:"cases"`
}

type scheduleRef struct {
	Expression string `json:"expression"`
	Timezone   string `json:"timezone"`
}

type semanticsCase struct {
	Name           string       `json:"name"`
	Kind           string       `json:"kind"`
	Expression     string       `json:"expression"`
	Timezone       string       `json:"timezone"`
	After          string       `json:"after"`
	Before         string       `json:"before"`
	Want           string       `json:"want"`
	Input          string       `json:"input"`
	Error          string       `json:"error"`
	WantExpression string       `json:"wantExpression"`
	WantTimezone   string       `json:"wantTimezone"`
	A              *scheduleRef `json:"a"`
	B              *scheduleRef `json:"b"`
}

func sentinelByName(t *testing.T, name string) error {
	t.Helper()
	switch name {
	case "ErrInvalidExpression":
		return wallcron.ErrInvalidExpression
	case "ErrInvalidTimezone":
		return wallcron.ErrInvalidTimezone
	case "ErrTimezoneUnavailable":
		return wallcron.ErrTimezoneUnavailable
	case "ErrNoOccurrence":
		return wallcron.ErrNoOccurrence
	default:
		t.Fatalf("unknown sentinel %q in fixture", name)
		return nil
	}
}

// TestSemanticsFixtures runs the hand-authored fixtures in
// testdata/semantics.json. They are never regenerated; the generated
// corpus is a separate file with separate metadata.
func TestSemanticsFixtures(t *testing.T) {
	contents, err := os.ReadFile("testdata/semantics.json")
	if err != nil {
		t.Fatalf("read semantics fixtures: %v", err)
	}
	file, err := decodeSemanticsFile(contents)
	if err != nil {
		t.Fatalf("parse semantics fixtures: %v", err)
	}
	if file.SchemaVersion != 1 || file.CanonicalVersion != "wc1" {
		t.Fatalf("fixture metadata schema=%d canonical=%q, want 1/wc1", file.SchemaVersion, file.CanonicalVersion)
	}
	if file.CatalogVersion != wallcron.TimezoneCatalogVersion() {
		t.Fatalf("fixture catalog %q, library catalog %q; review fixtures on catalog update",
			file.CatalogVersion, wallcron.TimezoneCatalogVersion())
	}
	seen := make(map[string]bool)
	for _, tc := range file.Cases {
		if seen[tc.Name] {
			t.Errorf("duplicate fixture name %q", tc.Name)
		}
		seen[tc.Name] = true
		t.Run(tc.Name, func(t *testing.T) { runSemanticsCase(t, &tc) })
	}
}

// decodeSemanticsFile decodes the fixture file strictly: unknown
// fields are an error, so a future field (for example a revived
// "status") cannot be silently ignored by an older test harness.
func decodeSemanticsFile(contents []byte) (semanticsFile, error) {
	var file semanticsFile
	err := decodeStrictJSON(contents, &file)
	return file, err
}

// decodeStrictJSON decodes exactly one JSON value: unknown fields
// and any trailing data are errors. The trailing check requires
// io.EOF from a second decode, since Decoder.More reports false
// for a stray closing delimiter.
func decodeStrictJSON[T any](contents []byte, file *T) error {
	decoder := json.NewDecoder(bytes.NewReader(contents))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(file); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("trailing data after JSON")
	}
	return nil
}

// TestSemanticsFixtureUnknownFieldRejected pins the strict decoding.
func TestSemanticsFixtureUnknownFieldRejected(t *testing.T) {
	if _, err := decodeSemanticsFile([]byte(`{"cases":[{"name":"x","status":"deferred"}]}`)); err == nil {
		t.Errorf("decodeSemanticsFile with unknown status field succeeded, want error")
	}
	if _, err := decodeSemanticsFile([]byte(`{"cases":[]} {"cases":[]}`)); err == nil {
		t.Errorf("decodeSemanticsFile with trailing JSON succeeded, want error")
	}
	for _, suffix := range []string{"]", "}"} {
		if _, err := decodeSemanticsFile([]byte(`{"cases":[]}` + suffix)); err == nil {
			t.Errorf("decodeSemanticsFile with trailing %q succeeded, want error", suffix)
		}
	}
}

func runSemanticsCase(t *testing.T, tc *semanticsCase) {
	t.Helper()
	parseTime := func(s string) time.Time {
		parsed, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatalf("fixture time %q: %v", s, err)
		}
		return parsed
	}
	switch tc.Kind {
	case "next":
		got, err := wallcron.NextAfter(tc.Expression, tc.Timezone, parseTime(tc.After))
		if err != nil {
			t.Fatalf("NextAfter: %v", err)
		}
		if want := parseTime(tc.Want); !got.Equal(want) {
			t.Errorf("next = %s, want %s", got.Format(time.RFC3339), tc.Want)
		}
	case "noOccurrence":
		schedule, err := wallcron.Parse(tc.Expression, tc.Timezone)
		if err != nil {
			t.Fatalf("Parse: %v, want success (Parse does not check occurrence)", err)
		}
		if err := schedule.ValidateAt(parseTime(tc.After)); !errors.Is(err, wallcron.ErrNoOccurrence) {
			t.Errorf("ValidateAt error = %v, want ErrNoOccurrence", err)
		}
	case "prev":
		// The fixture pins the Prev contract,
		// including the midnight-fold case where the previous
		// occurrence sits on a later local date than the anchor; the
		// expected value is verified against the library and an
		// independent instant-scan oracle so the fixture is proven.
		got, err := wallcron.PrevBefore(tc.Expression, tc.Timezone, parseTime(tc.Before))
		if err != nil {
			t.Fatalf("PrevBefore: %v", err)
		}
		oracle := oraclePrev(t, tc.Expression, tc.Timezone, parseTime(tc.Before))
		if want := parseTime(tc.Want); !got.Equal(want) || !oracle.Equal(want) {
			t.Errorf("prev = %s, oracle = %s, fixture want %s", got.Format(time.RFC3339), oracle.Format(time.RFC3339), tc.Want)
		}
	case "canonical":
		got, err := wallcron.Canonical(tc.Expression, tc.Timezone)
		if err != nil {
			t.Fatalf("Canonical: %v", err)
		}
		if got != tc.Want {
			t.Errorf("canonical = %q, want %q", got, tc.Want)
		}
	case "canonicalEqual", "canonicalDistinct":
		a, err := wallcron.Parse(tc.A.Expression, tc.A.Timezone)
		if err != nil {
			t.Fatalf("Parse a: %v", err)
		}
		b, err := wallcron.Parse(tc.B.Expression, tc.B.Timezone)
		if err != nil {
			t.Fatalf("Parse b: %v", err)
		}
		equal := a.Equal(b)
		if tc.Kind == "canonicalEqual" && !equal {
			t.Errorf("want equal, canonical %q vs %q", a.Canonical(), b.Canonical())
		}
		if tc.Kind == "canonicalDistinct" && equal {
			t.Errorf("want distinct, both canonical %q", a.Canonical())
		}
		if equal != (a.Canonical() == b.Canonical()) {
			t.Errorf("Equal and canonical-string equality disagree")
		}
	case "timezone":
		got, err := wallcron.CanonicalTimezone(tc.Input)
		if err != nil || got != tc.Want {
			t.Errorf("CanonicalTimezone(%q) = (%q, %v), want (%q, nil)", tc.Input, got, err, tc.Want)
		}
	case "timezoneError":
		_, err := wallcron.CanonicalTimezone(tc.Input)
		if !errors.Is(err, sentinelByName(t, tc.Error)) {
			t.Errorf("CanonicalTimezone(%q) error = %v, want %s", tc.Input, err, tc.Error)
		}
	case "parseError":
		_, err := wallcron.Parse(tc.Expression, tc.Timezone)
		if !errors.Is(err, sentinelByName(t, tc.Error)) {
			t.Errorf("Parse(%q, %q) error = %v, want %s", tc.Expression, tc.Timezone, err, tc.Error)
		}
	case "parse":
		schedule, err := wallcron.Parse(tc.Expression, tc.Timezone)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if schedule.Expression() != tc.WantExpression || schedule.Timezone() != tc.WantTimezone {
			t.Errorf("Parse = (%q, %q), want (%q, %q)",
				schedule.Expression(), schedule.Timezone(), tc.WantExpression, tc.WantTimezone)
		}
	default:
		t.Fatalf("unknown fixture kind %q", tc.Kind)
	}
}

// oraclePrev scans wall-minute candidate instants and returns the last
// matching firing instant strictly before the anchor, applying the fold
// split (fixed fields count a repeated wall time only at its first
// instant). The scan starts well before the anchor so first passes are
// recorded, and runs to the anchor, so occurrences on later local dates
// whose instants precede the anchor are found. Only the numeric field
// forms used in prev fixtures are supported.
func oraclePrev(t *testing.T, expression, timezone string, before time.Time) time.Time {
	t.Helper()
	location, err := time.LoadLocation(timezone)
	if err != nil {
		t.Fatalf("LoadLocation(%q): %v", timezone, err)
	}
	bounds := [][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 6}}
	tokens := strings.Fields(expression)
	if len(tokens) != len(bounds) {
		t.Fatalf("oracle expression %q: want five fields", expression)
	}
	fields := make([]oracleField, len(tokens))
	for i, token := range tokens {
		fields[i] = parseOracleField(t, token, bounds[i][0], bounds[i][1])
	}
	bothFolds := fields[0].star || fields[1].star
	seen := make(map[int64]bool)
	var best time.Time
	start := before.Add(-72 * time.Hour).Truncate(time.Minute)
	for minuteStart := start; minuteStart.Before(before); minuteStart = minuteStart.Add(time.Minute) {
		for _, instant := range minuteCandidates(minuteStart, location) {
			if !instant.Before(before) {
				continue
			}
			local := instant.In(location)
			if local.Second() != 0 {
				continue
			}
			if !bothFolds {
				wallMinute := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), 0, 0, time.UTC).Unix()
				if seen[wallMinute] {
					continue
				}
				seen[wallMinute] = true
			}
			if oracleMatches(fields, local) {
				best = instant.UTC()
			}
		}
	}
	if best.IsZero() {
		t.Fatalf("oracle found no occurrence of %q in %q before %s", expression, timezone, before)
	}
	return best
}
