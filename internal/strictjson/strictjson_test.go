package strictjson_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/hitesh22rana/wallcron/internal/strictjson"
)

type inner struct {
	Name string `json:"name"`
}

type outer struct {
	Cases   []inner     `json:"cases"`
	Ref     *inner      `json:"ref"`
	Pair    [2]string   `json:"pair"`
	Pairs   [][2]string `json:"pairs"`
	PairPtr *[2]string  `json:"pairPtr"`
	Count   int         `json:"count"`
	Plain   string
	Ignored string `json:"-"`
}

func TestDecodeAcceptsExactKeys(t *testing.T) {
	var got outer
	contents := []byte(`{"cases":[{"name":"x"}],"ref":null,"pair":["a","b"],"pairs":[["c","d"]],"pairPtr":null,"count":2,"Plain":"p"}` + "\n")
	if err := strictjson.Decode(contents, &got); err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(got.Cases) != 1 || got.Cases[0].Name != "x" || got.Ref != nil ||
		got.Pair != [2]string{"a", "b"} || len(got.Pairs) != 1 || got.Pairs[0] != [2]string{"c", "d"} ||
		got.PairPtr != nil || got.Count != 2 || got.Plain != "p" {
		t.Errorf("Decode = %+v, want the exact-key document", got)
	}
	var pointed outer
	if err := strictjson.Decode([]byte(`{"ref":{"name":"y"}}`), &pointed); err != nil {
		t.Fatalf("Decode pointer field: %v", err)
	}
	if pointed.Ref == nil || pointed.Ref.Name != "y" {
		t.Errorf("Decode pointer field = %+v, want ref name y", pointed)
	}
}

func TestDecodeRejects(t *testing.T) {
	for name, contents := range map[string]string{
		"unknown field":         `{"status":"deferred"}`,
		"case-variant field":    `{"Cases":[]}`,
		"lowercase plain":       `{"plain":"p"}`,
		"ignored field":         `{"Ignored":"x"}`,
		"duplicate field":       `{"count":1,"count":2}`,
		"duplicate nested":      `{"cases":[{"name":"x","name":"y"}]}`,
		"case-variant nested":   `{"cases":[{"Name":"x"}]}`,
		"duplicate plus exact":  `{"Cases":[],"cases":[]}`,
		"trailing bracket":      `{"count":1}]`,
		"trailing brace":        `{"count":1}}`,
		"trailing value":        `{"count":1} {"count":2}`,
		"empty":                 ``,
		"not an object":         `[]`,
		"scalar for object":     `1`,
		"object for slice":      `{"cases":{}}`,
		"scalar for slice":      `{"cases":1}`,
		"object for scalar":     `{"count":{}}`,
		"array for scalar":      `{"count":[]}`,
		"wrong scalar type":     `{"count":"x"}`,
		"truncated":             `{"count":1`,
		"truncated array":       `{"cases":[`,
		"truncated nested":      `{"cases":[{"name":"x"}`,
		"array too short":       `{"pair":["a"]}`,
		"array too long":        `{"pair":["a","b","c"]}`,
		"null array":            `{"pair":null}`,
		"null array element":    `{"pairs":[null]}`,
		"top-level null":        `null`,
		"escaped duplicate":     `{"count":1,"\u0063ount":2}`,
		"truncated after comma": `{"count":1,`,
		"trailing garbage":      `{"count":1} garbage`,
		"trailing null":         `{"count":1} null`,
	} {
		t.Run(name, func(t *testing.T) {
			var got outer
			if err := strictjson.Decode([]byte(contents), &got); err == nil {
				t.Errorf("Decode(%s) succeeded, want error", contents)
			}
		})
	}
}

func TestDecodeRejectsBadTargets(t *testing.T) {
	var notStruct []inner
	var nilOuter *outer
	for name, target := range map[string]any{
		"nil":            nil,
		"non-pointer":    outer{},
		"nil pointer":    nilOuter,
		"pointer slice":  &notStruct,
		"pointer scalar": new(int),
	} {
		t.Run(name, func(t *testing.T) {
			if err := strictjson.Decode([]byte(`{}`), target); err == nil {
				t.Errorf("Decode with %s target succeeded, want error", name)
			}
		})
	}
}

func TestDecodeErrorNamesField(t *testing.T) {
	var got outer
	err := strictjson.Decode([]byte(`{"count":1,"count":2}`), &got)
	if err == nil || !strings.Contains(err.Error(), `duplicate field "count"`) {
		t.Errorf("duplicate error = %v, want it to name the field", err)
	}
	err = strictjson.Decode([]byte(`{"Cases":[]}`), &got)
	if err == nil || !strings.Contains(err.Error(), `unknown or misspelled field "Cases"`) {
		t.Errorf("case-variant error = %v, want it to name the field", err)
	}
}

type withEmbedded struct {
	inner
	Count int `json:"count"`
}

type custom struct{ Value string }

func (c *custom) UnmarshalJSON([]byte) error { return nil }

type withCustom struct {
	C custom `json:"c"`
}

type withUnexported struct {
	Count  int `json:"count"`
	hidden string
}

func TestDecodeRejectsUnsupportedShapes(t *testing.T) {
	var embedded withEmbedded
	if err := strictjson.Decode([]byte(`{"count":1}`), &embedded); err == nil {
		t.Errorf("Decode embedded target succeeded, want error")
	}
	duplicateType := reflect.StructOf([]reflect.StructField{
		{Name: "A", Type: reflect.TypeOf(0), Tag: `json:"x"`},
		{Name: "B", Type: reflect.TypeOf(0), Tag: `json:"x"`},
	})
	duplicate := reflect.New(duplicateType).Interface()
	if err := strictjson.Decode([]byte(`{"x":1}`), duplicate); err == nil {
		t.Errorf("Decode duplicate-tag target succeeded, want error")
	}
	var customTarget withCustom
	if err := strictjson.Decode([]byte(`{"c":"x"}`), &customTarget); err == nil {
		t.Errorf("Decode custom-unmarshaler target succeeded, want error")
	}
	var unexported withUnexported
	if err := strictjson.Decode([]byte(`{"count":3}`), &unexported); err != nil {
		t.Fatalf("Decode unexported-field target: %v", err)
	}
	if unexported.Count != 3 || unexported.hidden != "" {
		t.Errorf("Decode unexported-field target = %+v, want count 3", unexported)
	}
}

type textCustom string

func (c *textCustom) UnmarshalText([]byte) error { return nil }

type withTextCustom struct {
	C textCustom `json:"c"`
}

type withCustomSlice struct {
	Items []custom `json:"items"`
}

type topCustom struct {
	Count int `json:"count"`
}

func (c *topCustom) UnmarshalJSON([]byte) error { return nil }

func TestDecodeRejectsUnmarshalerPositions(t *testing.T) {
	var top topCustom
	if err := strictjson.Decode([]byte(`{"count":1}`), &top); err == nil {
		t.Errorf("Decode top-level custom unmarshaler succeeded, want error")
	}
	var slice withCustomSlice
	if err := strictjson.Decode([]byte(`{"items":[{"Value":"x"}]}`), &slice); err == nil {
		t.Errorf("Decode slice-element custom unmarshaler succeeded, want error")
	}
	var text withTextCustom
	if err := strictjson.Decode([]byte(`{"c":"x"}`), &text); err == nil {
		t.Errorf("Decode text unmarshaler field succeeded, want error")
	}
}

type withTagForms struct {
	inner  `json:"-"`
	Plain2 string `json:",omitempty"`
}

func TestDecodeTagForms(t *testing.T) {
	var got withTagForms
	if err := strictjson.Decode([]byte(`{"Plain2":"p"}`), &got); err != nil {
		t.Fatalf("Decode tag forms: %v", err)
	}
	if got.Plain2 != "p" {
		t.Errorf("Decode tag forms = %+v, want Plain2 p", got)
	}
	if err := strictjson.Decode([]byte(`{"plain2":"p"}`), &got); err == nil {
		t.Errorf("Decode lowercase Plain2 succeeded, want error")
	}
	// A field literally named "-" uses the "-,omitempty" tag form;
	// build it reflectively so vet does not flag the test type.
	dashType := reflect.StructOf([]reflect.StructField{
		{Name: "Dash", Type: reflect.TypeOf(""), Tag: `json:"-,omitempty"`},
	})
	dash := reflect.New(dashType)
	if err := strictjson.Decode([]byte(`{"-":"d"}`), dash.Interface()); err != nil {
		t.Fatalf("Decode dash field: %v", err)
	}
	if got := dash.Elem().Field(0).String(); got != "d" {
		t.Errorf("Decode dash field = %q, want d", got)
	}
	var unexported withUnexported
	if err := strictjson.Decode([]byte(`{"hidden":"x"}`), &unexported); err == nil {
		t.Errorf("Decode unexported field key succeeded, want error")
	}
}
