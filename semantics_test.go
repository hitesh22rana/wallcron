package wallcron_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
	"github.com/hitesh22rana/wallcron/internal/strictjson"
)

type semanticsFile struct {
	SchemaVersion    int             `json:"schemaVersion"`
	CanonicalVersion string          `json:"canonicalVersion"`
	CatalogVersion   string          `json:"catalogVersion"`
	Notes            []string        `json:"notes"`
	Cases            []semanticsCase `json:"cases"`
}

type scheduleRef struct {
	Expression string      `json:"expression"`
	Timezone   string      `json:"timezone"`
	Options    *optionsRef `json:"options"`
}

// optionsRef is the fixture spelling of wallcron.Options: policy
// names as FoldPolicy.String and GapPolicy.String render them.
type optionsRef struct {
	Fold    string `json:"fold"`
	Gap     string `json:"gap"`
	Seconds bool   `json:"seconds"`
}

func (r *optionsRef) options(t *testing.T) wallcron.Options {
	t.Helper()
	if r == nil {
		return wallcron.Options{}
	}
	var options wallcron.Options
	switch r.Fold {
	case "", "default":
		options.Fold = wallcron.FoldDefault
	case "first":
		options.Fold = wallcron.FoldFirst
	case "second":
		options.Fold = wallcron.FoldSecond
	case "both":
		options.Fold = wallcron.FoldBoth
	default:
		t.Fatalf("unknown fold policy %q in fixture", r.Fold)
	}
	switch r.Gap {
	case "", "skip":
		options.Gap = wallcron.GapSkip
	case "shift-forward":
		options.Gap = wallcron.GapShiftForward
	case "shift-backward":
		options.Gap = wallcron.GapShiftBackward
	default:
		t.Fatalf("unknown gap policy %q in fixture", r.Gap)
	}
	options.Seconds = r.Seconds
	return options
}

// fieldsRef is the fixture spelling of wallcron.Fields. Seconds is
// null for a five-field schedule.
type fieldsRef struct {
	Seconds        []int `json:"seconds"`
	Minutes        []int `json:"minutes"`
	Hours          []int `json:"hours"`
	DaysOfMonth    []int `json:"daysOfMonth"`
	Months         []int `json:"months"`
	DaysOfWeek     []int `json:"daysOfWeek"`
	SecondStar     bool  `json:"secondStar"`
	MinuteStar     bool  `json:"minuteStar"`
	HourStar       bool  `json:"hourStar"`
	DayOfMonthStar bool  `json:"dayOfMonthStar"`
	DayOfWeekStar  bool  `json:"dayOfWeekStar"`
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
	Options        *optionsRef  `json:"options"`
	WantFields     *fieldsRef   `json:"wantFields"`
	WantJSON       string       `json:"wantJSON"`
	WantText       string       `json:"wantText"`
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
	if err := validateSemanticsFile(&file); err != nil {
		t.Fatal(err)
	}
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) { runSemanticsCase(t, &tc) })
	}
}

// validateSemanticsFile checks fixture metadata and that the
// hand-authored cases exist: an empty or omitted cases collection
// must fail loudly instead of silently running no fixtures.
func validateSemanticsFile(file *semanticsFile) error {
	if file.SchemaVersion != 1 || file.CanonicalVersion != "wc1" {
		return fmt.Errorf("fixture metadata schema=%d canonical=%q, want 1/wc1",
			file.SchemaVersion, file.CanonicalVersion)
	}
	if file.CatalogVersion != wallcron.TimezoneCatalogVersion() {
		return fmt.Errorf("fixture catalog %q, library catalog %q; review fixtures on catalog update",
			file.CatalogVersion, wallcron.TimezoneCatalogVersion())
	}
	if len(file.Cases) == 0 {
		return errors.New("semantics fixture has no cases")
	}
	seen := make(map[string]bool, len(file.Cases))
	for i := range file.Cases {
		tc := &file.Cases[i]
		if seen[tc.Name] {
			return fmt.Errorf("duplicate fixture name %q", tc.Name)
		}
		seen[tc.Name] = true
	}
	return nil
}

// decodeSemanticsFile decodes the fixture file strictly: unknown,
// duplicate and case-variant fields and trailing data are errors, so
// a future field (for example a revived "status") cannot be silently
// ignored by an older test harness.
func decodeSemanticsFile(contents []byte) (semanticsFile, error) {
	var file semanticsFile
	err := strictjson.Decode(contents, &file)
	return file, err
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
	for name, contents := range map[string]string{
		"duplicate field":     `{"cases":[],"cases":[]}`,
		"case-variant field":  `{"Cases":[]}`,
		"duplicate nested":    `{"cases":[{"name":"x","name":"y"}]}`,
		"case-variant nested": `{"cases":[{"Name":"x"}]}`,
	} {
		if _, err := decodeSemanticsFile([]byte(contents)); err == nil {
			t.Errorf("decodeSemanticsFile with %s succeeded, want error", name)
		}
	}
}

// TestValidateSemanticsFileRejectsEmptyCases pins the empty-fixture
// guard: empty, omitted and null cases collections are errors, as
// are duplicate names and stale metadata.
func TestValidateSemanticsFileRejectsEmptyCases(t *testing.T) {
	valid := semanticsFile{
		SchemaVersion:    1,
		CanonicalVersion: "wc1",
		CatalogVersion:   wallcron.TimezoneCatalogVersion(),
		Cases:            []semanticsCase{{Name: "x"}},
	}
	if err := validateSemanticsFile(&valid); err != nil {
		t.Fatalf("validateSemanticsFile(valid): %v", err)
	}
	for name, mutate := range map[string]func(*semanticsFile){
		"empty cases":    func(f *semanticsFile) { f.Cases = []semanticsCase{} },
		"omitted cases":  func(f *semanticsFile) { f.Cases = nil },
		"duplicate name": func(f *semanticsFile) { f.Cases = append(f.Cases, semanticsCase{Name: "x"}) },
		"bad schema":     func(f *semanticsFile) { f.SchemaVersion = 2 },
		"bad canonical":  func(f *semanticsFile) { f.CanonicalVersion = "wc2" },
		"bad catalog":    func(f *semanticsFile) { f.CatalogVersion = "1900a" },
	} {
		file := valid
		file.Cases = append([]semanticsCase(nil), valid.Cases...)
		mutate(&file)
		if err := validateSemanticsFile(&file); err == nil {
			t.Errorf("validateSemanticsFile with %s succeeded, want error", name)
		}
	}
	// The decoded forms of empty, omitted and null cases all reach
	// the guard as a zero-length collection.
	for _, contents := range []string{
		`{"schemaVersion":1,"canonicalVersion":"wc1","catalogVersion":"` + wallcron.TimezoneCatalogVersion() + `","cases":[]}`,
		`{"schemaVersion":1,"canonicalVersion":"wc1","catalogVersion":"` + wallcron.TimezoneCatalogVersion() + `"}`,
		`{"schemaVersion":1,"canonicalVersion":"wc1","catalogVersion":"` + wallcron.TimezoneCatalogVersion() + `","cases":null}`,
	} {
		file, err := decodeSemanticsFile([]byte(contents))
		if err != nil {
			t.Fatalf("decodeSemanticsFile(%s): %v", contents, err)
		}
		if err := validateSemanticsFile(&file); err == nil {
			t.Errorf("validateSemanticsFile(%s) succeeded, want empty-cases error", contents)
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
		got, err := wallcron.NextAfterWithOptions(tc.Expression, tc.Timezone,
			tc.Options.options(t), parseTime(tc.After))
		if err != nil {
			t.Fatalf("NextAfter: %v", err)
		}
		if want := parseTime(tc.Want); !got.Equal(want) {
			t.Errorf("next = %s, want %s", got.Format(time.RFC3339), tc.Want)
		}
	case "noOccurrence":
		schedule, err := wallcron.ParseWithOptions(tc.Expression, tc.Timezone, tc.Options.options(t))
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
		// expected value is verified against the library and, for
		// default five-field cases, an independent instant-scan
		// oracle so the fixture is proven.
		got, err := wallcron.PrevBeforeWithOptions(tc.Expression, tc.Timezone,
			tc.Options.options(t), parseTime(tc.Before))
		if err != nil {
			t.Fatalf("PrevBefore: %v", err)
		}
		want := parseTime(tc.Want)
		if !got.Equal(want) {
			t.Errorf("prev = %s, fixture want %s", got.Format(time.RFC3339), tc.Want)
		}
		// The instant-scan oracle covers five-field default
		// schedules only; a case with non-default options rests on
		// the hand-authored expectation. An explicitly default
		// options object still gets the oracle.
		if tc.Options.options(t) == (wallcron.Options{}) {
			if oracle := oraclePrev(t, tc.Expression, tc.Timezone, parseTime(tc.Before)); !oracle.Equal(want) {
				t.Errorf("oracle = %s, fixture want %s", oracle.Format(time.RFC3339), tc.Want)
			}
		}
	case "canonical":
		got, err := wallcron.CanonicalWithOptions(tc.Expression, tc.Timezone, tc.Options.options(t))
		if err != nil {
			t.Fatalf("Canonical: %v", err)
		}
		if got != tc.Want {
			t.Errorf("canonical = %q, want %q", got, tc.Want)
		}
	case "canonicalEqual", "canonicalDistinct":
		a, err := wallcron.ParseWithOptions(tc.A.Expression, tc.A.Timezone, tc.A.Options.options(t))
		if err != nil {
			t.Fatalf("Parse a: %v", err)
		}
		b, err := wallcron.ParseWithOptions(tc.B.Expression, tc.B.Timezone, tc.B.Options.options(t))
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
		_, err := wallcron.ParseWithOptions(tc.Expression, tc.Timezone, tc.Options.options(t))
		if !errors.Is(err, sentinelByName(t, tc.Error)) {
			t.Errorf("Parse(%q, %q) error = %v, want %s", tc.Expression, tc.Timezone, err, tc.Error)
		}
	case "parse":
		schedule, err := wallcron.ParseWithOptions(tc.Expression, tc.Timezone, tc.Options.options(t))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if schedule.Expression() != tc.WantExpression || schedule.Timezone() != tc.WantTimezone {
			t.Errorf("Parse = (%q, %q), want (%q, %q)",
				schedule.Expression(), schedule.Timezone(), tc.WantExpression, tc.WantTimezone)
		}
	case "fields":
		if tc.WantFields == nil {
			t.Fatal("fields fixture case has no wantFields")
		}
		schedule, err := wallcron.ParseWithOptions(tc.Expression, tc.Timezone, tc.Options.options(t))
		if err != nil {
			t.Fatalf("ParseWithOptions: %v", err)
		}
		got, want := schedule.Fields(), tc.WantFields
		if (got.Seconds == nil) != (want.Seconds == nil) ||
			!slices.Equal(got.Seconds, want.Seconds) ||
			!slices.Equal(got.Minutes, want.Minutes) ||
			!slices.Equal(got.Hours, want.Hours) ||
			!slices.Equal(got.DaysOfMonth, want.DaysOfMonth) ||
			!slices.Equal(got.Months, want.Months) ||
			!slices.Equal(got.DaysOfWeek, want.DaysOfWeek) ||
			got.SecondStar != want.SecondStar ||
			got.MinuteStar != want.MinuteStar ||
			got.HourStar != want.HourStar ||
			got.DayOfMonthStar != want.DayOfMonthStar ||
			got.DayOfWeekStar != want.DayOfWeekStar {
			t.Errorf("Fields() = %+v, want %+v", got, *want)
		}
	case "serialization":
		schedule, err := wallcron.ParseWithOptions(tc.Expression, tc.Timezone, tc.Options.options(t))
		if err != nil {
			t.Fatalf("ParseWithOptions: %v", err)
		}
		encoded, err := json.Marshal(schedule)
		if err != nil {
			t.Fatalf("MarshalJSON: %v", err)
		}
		if string(encoded) != tc.WantJSON {
			t.Errorf("MarshalJSON = %s, want %s", encoded, tc.WantJSON)
		}
		text, err := schedule.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText: %v", err)
		}
		if string(text) != tc.WantText {
			t.Errorf("MarshalText = %s, want %s", text, tc.WantText)
		}
		var fromJSON, fromText wallcron.Schedule
		if err := json.Unmarshal(encoded, &fromJSON); err != nil {
			t.Fatalf("UnmarshalJSON: %v", err)
		}
		if err := fromText.UnmarshalText(text); err != nil {
			t.Fatalf("UnmarshalText: %v", err)
		}
		for name, loaded := range map[string]*wallcron.Schedule{"json": &fromJSON, "text": &fromText} {
			if !loaded.Equal(schedule) || loaded.Options() != schedule.Options() {
				t.Errorf("%s round-trip = %s options %+v, want %s options %+v",
					name, loaded, loaded.Options(), schedule, schedule.Options())
			}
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
