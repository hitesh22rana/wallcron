package wallcron_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hitesh22rana/wallcron"
)

// TestScheduleJSONRoundTrip pins the wire form and that loading goes
// through ParseWithOptions: expression spelling and descriptors are preserved,
// timezone aliases canonicalize, and impossible schedules round-trip
// because Parse never checks occurrence.
func TestScheduleJSONRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		expression, timezone string
		wantJSON             string
		wantExpression       string
		wantTimezone         string
	}{
		{"30 9 * * MON-FRI", "Asia/Kolkata", `{"expression":"30 9 * * MON-FRI","timezone":"Asia/Kolkata"}`, "30 9 * * MON-FRI", "Asia/Kolkata"},
		{"@daily", "Etc/UTC", `{"expression":"@daily","timezone":"UTC"}`, "@daily", "UTC"},
		{"0 0 30 2 *", "UTC", `{"expression":"0 0 30 2 *","timezone":"UTC"}`, "0 0 30 2 *", "UTC"},
		{"*/5,0 1 * * *", "us/eastern", `{"expression":"*/5,0 1 * * *","timezone":"America/New_York"}`, "*/5,0 1 * * *", "America/New_York"},
	} {
		schedule, err := wallcron.Parse(tc.expression, tc.timezone)
		if err != nil {
			t.Fatalf("Parse(%q, %q): %v", tc.expression, tc.timezone, err)
		}
		data, err := json.Marshal(schedule)
		if err != nil {
			t.Fatalf("Marshal(%q): %v", tc.expression, err)
		}
		if string(data) != tc.wantJSON {
			t.Errorf("Marshal(%q, %q) = %s, want %s", tc.expression, tc.timezone, data, tc.wantJSON)
		}
		// A Schedule stored by value marshals identically, not as {}.
		byValue, err := json.Marshal(*schedule)
		if err != nil {
			t.Fatalf("Marshal by value(%q): %v", tc.expression, err)
		}
		if string(byValue) != tc.wantJSON {
			t.Errorf("Marshal by value(%q, %q) = %s, want %s", tc.expression, tc.timezone, byValue, tc.wantJSON)
		}
		var loaded wallcron.Schedule
		if err := json.Unmarshal(data, &loaded); err != nil {
			t.Fatalf("Unmarshal(%s): %v", data, err)
		}
		if !schedule.Equal(&loaded) || loaded.Expression() != tc.wantExpression || loaded.Timezone() != tc.wantTimezone {
			t.Errorf("round trip of %s = %q @ %q, want %q @ %q, equal",
				data, loaded.Expression(), loaded.Timezone(), tc.wantExpression, tc.wantTimezone)
		}
	}
}

// TestScheduleJSONEmbedded pins Schedule inside structs and maps, by
// value and by pointer, including nil pointer as JSON null.
func TestScheduleJSONEmbedded(t *testing.T) {
	schedule, err := wallcron.Parse("30 9 * * MON-FRI", "Asia/Kolkata")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	type job struct {
		Name     string             `json:"name"`
		Schedule wallcron.Schedule  `json:"schedule"`
		Pointer  *wallcron.Schedule `json:"pointer"`
		Missing  *wallcron.Schedule `json:"missing"`
	}
	data, err := json.Marshal(job{Name: "report", Schedule: *schedule, Pointer: schedule})
	if err != nil {
		t.Fatalf("Marshal job: %v", err)
	}
	want := `{"name":"report","schedule":{"expression":"30 9 * * MON-FRI","timezone":"Asia/Kolkata"},` +
		`"pointer":{"expression":"30 9 * * MON-FRI","timezone":"Asia/Kolkata"},"missing":null}`
	if string(data) != want {
		t.Errorf("Marshal job = %s, want %s", data, want)
	}
	var loaded job
	if err = json.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("Unmarshal job: %v", err)
	}
	if !schedule.Equal(&loaded.Schedule) || loaded.Pointer == nil || !schedule.Equal(loaded.Pointer) || loaded.Missing != nil {
		t.Errorf("round trip job = %+v, want schedule and pointer equal, missing nil", loaded)
	}

	byValue := map[string]wallcron.Schedule{"report": *schedule}
	data, err = json.Marshal(byValue)
	if err != nil {
		t.Fatalf("Marshal map: %v", err)
	}
	var loadedMap map[string]wallcron.Schedule
	if err := json.Unmarshal(data, &loadedMap); err != nil {
		t.Fatalf("Unmarshal map: %v", err)
	}
	got := loadedMap["report"]
	if !schedule.Equal(&got) {
		t.Errorf("round trip map schedule = %v, want %v", &got, schedule)
	}
}

// TestScheduleTextRoundTrip pins the text form.
func TestScheduleTextRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		expression, timezone string
		wantText             string
	}{
		{"30 9 * * MON-FRI", "Asia/Kolkata", "30 9 * * MON-FRI @ Asia/Kolkata"},
		{"@daily", "Etc/UTC", "@daily @ UTC"},
		{"0 0 30 2 *", "UTC", "0 0 30 2 * @ UTC"},
	} {
		schedule, err := wallcron.Parse(tc.expression, tc.timezone)
		if err != nil {
			t.Fatalf("Parse(%q, %q): %v", tc.expression, tc.timezone, err)
		}
		text, err := schedule.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%q): %v", tc.expression, err)
		}
		if string(text) != tc.wantText || schedule.String() != tc.wantText {
			t.Errorf("MarshalText(%q, %q) = %q, String = %q, want %q",
				tc.expression, tc.timezone, text, schedule.String(), tc.wantText)
		}
		var loaded wallcron.Schedule
		if err := loaded.UnmarshalText(text); err != nil {
			t.Fatalf("UnmarshalText(%q): %v", text, err)
		}
		if !schedule.Equal(&loaded) || loaded.Expression() != schedule.Expression() || loaded.Timezone() != schedule.Timezone() {
			t.Errorf("round trip of %q = %v, want %v", text, &loaded, schedule)
		}
	}
}

// TestScheduleUnmarshalRejects pins strict structure: duplicate,
// unknown and case-variant keys, missing, null and non-string
// fields, trailing data and the canonical identity form are all
// ErrInvalidSchedule, while content problems keep the Parse
// sentinels. Every failure leaves the receiver unchanged.
func TestScheduleUnmarshalRejects(t *testing.T) {
	valid, err := wallcron.Parse("30 9 * * MON-FRI", "Asia/Kolkata")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	for _, tc := range []struct {
		name  string
		input string
		want  error
	}{
		{"empty input", ``, wallcron.ErrInvalidSchedule},
		{"malformed", `x`, wallcron.ErrInvalidSchedule},
		{"null", `null`, wallcron.ErrInvalidSchedule},
		{"array", `[]`, wallcron.ErrInvalidSchedule},
		{"string", `"30 9 * * MON-FRI @ Asia/Kolkata"`, wallcron.ErrInvalidSchedule},
		{"number", `42`, wallcron.ErrInvalidSchedule},
		{"empty object", `{}`, wallcron.ErrInvalidSchedule},
		{"missing timezone", `{"expression":"@daily"}`, wallcron.ErrInvalidSchedule},
		{"missing expression", `{"timezone":"UTC"}`, wallcron.ErrInvalidSchedule},
		{"unknown field", `{"expression":"@daily","timezone":"UTC","extra":"x"}`, wallcron.ErrInvalidSchedule},
		{"unknown non-string field", `{"expression":"@daily","timezone":"UTC","extra":1}`, wallcron.ErrInvalidSchedule},
		{"case variant field", `{"Expression":"@daily","timezone":"UTC"}`, wallcron.ErrInvalidSchedule},
		{"duplicate expression", `{"expression":"@daily","expression":"@hourly","timezone":"UTC"}`, wallcron.ErrInvalidSchedule},
		{"duplicate timezone", `{"expression":"@daily","timezone":"UTC","timezone":"Asia/Kolkata"}`, wallcron.ErrInvalidSchedule},
		{"null expression", `{"expression":null,"timezone":"UTC"}`, wallcron.ErrInvalidSchedule},
		{"number timezone", `{"expression":"@daily","timezone":42}`, wallcron.ErrInvalidSchedule},
		{"object expression", `{"expression":{},"timezone":"UTC"}`, wallcron.ErrInvalidSchedule},
		{"empty expression", `{"expression":"","timezone":"UTC"}`, wallcron.ErrInvalidSchedule},
		{"empty timezone", `{"expression":"@daily","timezone":""}`, wallcron.ErrInvalidSchedule},
		{"blank expression", `{"expression":" ","timezone":"UTC"}`, wallcron.ErrInvalidSchedule},
		{"blank timezone", `{"expression":"@daily","timezone":" "}`, wallcron.ErrInvalidSchedule},
		{"truncated value", `{"expression":`, wallcron.ErrInvalidSchedule},
		{"truncated key", `{"expression":"@daily",`, wallcron.ErrInvalidSchedule},
		{"truncated object", `{"expression":"@daily","timezone":"UTC"`, wallcron.ErrInvalidSchedule},
		{"trailing object", `{"expression":"@daily","timezone":"UTC"} {}`, wallcron.ErrInvalidSchedule},
		{"trailing delimiter", `{"expression":"@daily","timezone":"UTC"}]`, wallcron.ErrInvalidSchedule},
		{"trailing garbage", `{"expression":"@daily","timezone":"UTC"} x`, wallcron.ErrInvalidSchedule},
		{"canonical form", `{"expression":"` + valid.Canonical() + `","timezone":"UTC"}`, wallcron.ErrInvalidExpression},
		{"bad expression", `{"expression":"60 * * * *","timezone":"UTC"}`, wallcron.ErrInvalidExpression},
		{"bad timezone", `{"expression":"@daily","timezone":"Mars/Olympus"}`, wallcron.ErrInvalidTimezone},
		{"host timezone", `{"expression":"@daily","timezone":"Local"}`, wallcron.ErrInvalidTimezone},
	} {
		t.Run("json/"+tc.name, func(t *testing.T) {
			anchor := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
			wantNextN := valid.NextN(anchor, 10)
			loaded := *valid
			err := loaded.UnmarshalJSON([]byte(tc.input))
			assertExactlyOneSentinel(t, err, tc.want)
			if loaded.Expression() != valid.Expression() || loaded.Timezone() != valid.Timezone() || loaded.String() != valid.String() ||
				loaded.Canonical() != valid.Canonical() || loaded.Location() != valid.Location() ||
				!slices.EqualFunc(loaded.NextN(anchor, 10), wantNextN, time.Time.Equal) {
				t.Errorf("failed UnmarshalJSON changed receiver to %v, want %v unchanged", &loaded, valid)
			}
		})
	}
	for _, tc := range []struct {
		name  string
		input string
		want  error
	}{
		{"empty input", ``, wallcron.ErrInvalidSchedule},
		{"no separator", `@daily UTC`, wallcron.ErrInvalidSchedule},
		{"empty expression", ` @ UTC`, wallcron.ErrInvalidSchedule},
		{"empty timezone", `@daily @ `, wallcron.ErrInvalidSchedule},
		{"blank timezone", "@daily @ \t", wallcron.ErrInvalidSchedule},
		{"blank expression", `   @ UTC`, wallcron.ErrInvalidSchedule},
		{"canonical form", valid.Canonical(), wallcron.ErrInvalidExpression},
		{"extra separator", `0 0 * * * @ UTC @ UTC`, wallcron.ErrInvalidExpression},
		{"bad expression", `60 * * * * @ UTC`, wallcron.ErrInvalidExpression},
		{"bad timezone", `@daily @ Mars/Olympus`, wallcron.ErrInvalidTimezone},
		{"host timezone", `@daily @ Local`, wallcron.ErrInvalidTimezone},
	} {
		t.Run("text/"+tc.name, func(t *testing.T) {
			anchor := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
			wantNextN := valid.NextN(anchor, 10)
			loaded := *valid
			err := loaded.UnmarshalText([]byte(tc.input))
			assertExactlyOneSentinel(t, err, tc.want)
			if loaded.Expression() != valid.Expression() || loaded.Timezone() != valid.Timezone() || loaded.String() != valid.String() ||
				loaded.Canonical() != valid.Canonical() || loaded.Location() != valid.Location() ||
				!slices.EqualFunc(loaded.NextN(anchor, 10), wantNextN, time.Time.Equal) {
				t.Errorf("failed UnmarshalText changed receiver to %v, want %v unchanged", &loaded, valid)
			}
		})
	}
}

// TestScheduleUnmarshalNilAndZero pins the receiver rules: loading
// into a zero Schedule is how it becomes valid, a nil receiver is an
// ErrInvalidSchedule error, marshaling a zero Schedule returns
// ErrInvalidSchedule, and a nil *Schedule marshals as JSON null.
func TestScheduleUnmarshalNilAndZero(t *testing.T) {
	var zero wallcron.Schedule
	if err := zero.UnmarshalJSON([]byte(`{"expression":"@daily","timezone":"UTC"}`)); err != nil {
		t.Fatalf("UnmarshalJSON into zero: %v", err)
	}
	if zero.Expression() != "@daily" || zero.Timezone() != "UTC" {
		t.Errorf("zero after load = %v, want @daily @ UTC", &zero)
	}
	var zeroText wallcron.Schedule
	if err := zeroText.UnmarshalText([]byte("@daily @ UTC")); err != nil {
		t.Fatalf("UnmarshalText into zero: %v", err)
	}
	if !zero.Equal(&zeroText) {
		t.Errorf("text load = %v, want %v", &zeroText, &zero)
	}

	var nilSchedule *wallcron.Schedule
	assertExactlyOneSentinel(t, nilSchedule.UnmarshalJSON([]byte(`{"expression":"@daily","timezone":"UTC"}`)), wallcron.ErrInvalidSchedule)
	assertExactlyOneSentinel(t, nilSchedule.UnmarshalText([]byte("@daily @ UTC")), wallcron.ErrInvalidSchedule)
	data, err := json.Marshal(nilSchedule)
	if err != nil {
		t.Fatalf("Marshal nil: %v", err)
	}
	if string(data) != "null" {
		t.Errorf("Marshal nil = %s, want null", data)
	}

	for name, marshal := range map[string]func() ([]byte, error){
		"MarshalJSON": func() ([]byte, error) { return wallcron.Schedule{}.MarshalJSON() },
		"MarshalText": func() ([]byte, error) { return wallcron.Schedule{}.MarshalText() },
	} {
		got, marshalErr := marshal()
		if got != nil {
			t.Errorf("%s on zero Schedule = %q, want nil", name, got)
		}
		assertExactlyOneSentinel(t, marshalErr, wallcron.ErrInvalidSchedule)
	}
	// A struct carrying a missing schedule fails to marshal with the
	// same sentinel, through encoding/json, instead of crashing.
	type job struct {
		Schedule wallcron.Schedule `json:"schedule"`
	}
	if _, marshalErr := json.Marshal(job{}); !errors.Is(marshalErr, wallcron.ErrInvalidSchedule) {
		t.Errorf("Marshal struct with zero Schedule error = %v, want ErrInvalidSchedule", marshalErr)
	}
	// Direct marshal calls on a nil *Schedule panic on the
	// value-receiver dereference; through encoding/json a nil pointer
	// is null and never calls them (pinned above).
	for name, marshal := range map[string]func(){
		"MarshalJSON": func() { _, _ = nilSchedule.MarshalJSON() }, //nolint:errcheck // panic expected
		"MarshalText": func() { _, _ = nilSchedule.MarshalText() }, //nolint:errcheck // panic expected
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s on nil *Schedule did not panic", name)
				}
			}()
			marshal()
		}()
	}
	// A nil *Schedule JSON map key marshals as an empty-string key
	// through encoding/json and does not load back; a zero pointer key
	// fails to marshal. The map-key error wrapping is encoding/json's
	// and varies by Go version, so only failure is pinned here.
	data, err = json.Marshal(map[*wallcron.Schedule]string{nil: "x"})
	if err != nil || string(data) != `{"":"x"}` {
		t.Errorf("Marshal nil map key = %s, %v, want {\"\":\"x\"}", data, err)
	}
	var roundTrip map[*wallcron.Schedule]string
	if err := json.Unmarshal(data, &roundTrip); err == nil {
		t.Errorf("Unmarshal nil map key form succeeded, want error")
	}
	if _, marshalErr := json.Marshal(map[*wallcron.Schedule]string{{}: "x"}); marshalErr == nil {
		t.Errorf("Marshal zero map key succeeded, want error")
	}
}

// assertExactlyOneSentinel pins the exactly-one-sentinel contract:
// the error wraps want and no other sentinel.
func assertExactlyOneSentinel(t *testing.T, err, want error) {
	t.Helper()
	if err == nil {
		t.Errorf("error = nil, want %v", want)
		return
	}
	for _, sentinel := range []error{
		wallcron.ErrInvalidExpression,
		wallcron.ErrInvalidTimezone,
		wallcron.ErrTimezoneUnavailable,
		wallcron.ErrNoOccurrence,
		wallcron.ErrInvalidSchedule,
		wallcron.ErrInvalidOptions,
	} {
		if errors.Is(err, sentinel) != errors.Is(sentinel, want) {
			t.Errorf("error %v: errors.Is(%v) = %v, want only %v", err, sentinel, errors.Is(err, sentinel), want)
		}
	}
}

// TestScheduleUnmarshalSuccessPaths pins loading over a valid
// receiver, reversed JSON field order, padded field values
// normalizing through Parse, allocation into a nil *Schedule
// variable, and null into an embedded value field erroring while
// null into a pointer field sets nil.
func TestScheduleUnmarshalSuccessPaths(t *testing.T) {
	loaded, err := wallcron.Parse("30 9 * * MON-FRI", "Asia/Kolkata")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err = loaded.UnmarshalJSON([]byte(`{"timezone":" UTC ","expression":" @daily "}`)); err != nil {
		t.Fatalf("UnmarshalJSON reversed padded: %v", err)
	}
	if loaded.Expression() != "@daily" || loaded.Timezone() != "UTC" {
		t.Errorf("load over valid = %v, want @daily @ UTC", loaded)
	}
	// Friday anchor: the next daily occurrence is Saturday, which the
	// previous MON-FRI restriction would skip if its weekday field
	// survived the overwrite.
	anchor := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	freshDaily, err := wallcron.Parse("@daily", "UTC")
	if err != nil {
		t.Fatalf("Parse fresh daily: %v", err)
	}
	if !loaded.Equal(freshDaily) || loaded.Canonical() != freshDaily.Canonical() {
		t.Errorf("canonical after JSON overwrite = %s, want %s", loaded.Canonical(), freshDaily.Canonical())
	}
	if got, want := loaded.Next(anchor), time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Next after JSON overwrite = %v, want %v (stale fields?)", got, want)
	}
	if err = loaded.UnmarshalText([]byte(" @hourly @  Asia/Kolkata ")); err != nil {
		t.Fatalf("UnmarshalText padded: %v", err)
	}
	if loaded.Expression() != "@hourly" || loaded.Timezone() != "Asia/Kolkata" {
		t.Errorf("text load over valid = %v, want @hourly @ Asia/Kolkata", loaded)
	}
	fresh, err := wallcron.Parse("@hourly", "Asia/Kolkata")
	if err != nil {
		t.Fatalf("Parse fresh: %v", err)
	}
	if !loaded.Equal(fresh) || loaded.Canonical() != fresh.Canonical() {
		t.Errorf("canonical after text overwrite = %s, want %s", loaded.Canonical(), fresh.Canonical())
	}
	if got, want := loaded.Next(anchor), fresh.Next(anchor); !got.Equal(want) {
		t.Errorf("Next after text overwrite = %v, want %v (stale fields?)", got, want)
	}

	var allocated *wallcron.Schedule
	if err = json.Unmarshal([]byte(`{"expression":"@daily","timezone":"UTC"}`), &allocated); err != nil {
		t.Fatalf("Unmarshal into nil pointer variable: %v", err)
	}
	if allocated == nil || allocated.Expression() != "@daily" {
		t.Errorf("allocated = %v, want @daily @ UTC", allocated)
	}

	type embedded struct {
		Value   wallcron.Schedule  `json:"value"`
		Pointer *wallcron.Schedule `json:"pointer"`
	}
	var withNull embedded
	assertExactlyOneSentinel(t, json.Unmarshal([]byte(`{"value":null,"pointer":null}`), &withNull), wallcron.ErrInvalidSchedule)
	var pointerOnly struct {
		Pointer *wallcron.Schedule `json:"pointer"`
	}
	pointerOnly.Pointer = loaded
	if err = json.Unmarshal([]byte(`{"pointer":null}`), &pointerOnly); err != nil {
		t.Fatalf("null into pointer field: %v", err)
	}
	if pointerOnly.Pointer != nil {
		t.Errorf("null into pointer field = %v, want nil", pointerOnly.Pointer)
	}
}

// TestScheduleUnmarshalErrorMessages pins the message-level
// contracts: key problems are named before value problems, a
// non-string known field is named as such, and the no-separator
// error does not echo the input.
func TestScheduleUnmarshalErrorMessages(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{`{"expression":"@daily","timezone":"UTC","extra":"x"}`, `unknown field "extra"`},
		{`{"expression":"@daily","timezone":"UTC","extra":1}`, `unknown field "extra"`},
		{`{"expression":42,"timezone":"UTC"}`, `field "expression" must be a string`},
		{`{"expression":"@daily","timezone":null}`, `field "timezone" must be a string`},
		{`{"expression":"@daily","expression":"@hourly","timezone":"UTC"}`, `duplicate field "expression"`},
	} {
		var loaded wallcron.Schedule
		err := loaded.UnmarshalJSON([]byte(tc.input))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("UnmarshalJSON(%s) error = %v, want message containing %q", tc.input, err, tc.want)
		}
	}
	input := strings.Repeat("x", 4096)
	var loaded wallcron.Schedule
	err := loaded.UnmarshalText([]byte(input))
	if err == nil || strings.Contains(err.Error(), input) {
		t.Errorf("UnmarshalText(no separator) error echoes the input: %v", err)
	}
}
