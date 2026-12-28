// Package strictjson decodes committed JSON data files strictly:
// exactly one JSON value, no unknown fields, no duplicate object
// keys, and object keys spelled exactly as the target struct's json
// tags spell them. encoding/json alone accepts duplicate keys (last
// wins) and case-variant keys (matched case-insensitively), either
// of which can silently change the meaning of a fixture or manifest.
//
// Supported target shapes are the plain data types used by those
// files: structs with plain exported fields, pointers, slices,
// fixed-size arrays (exact length enforced, null is not a
// substitute) and scalars. Embedded fields, duplicate json tag
// names and custom unmarshaler types (json.Unmarshaler and
// encoding.TextUnmarshaler) are rejected loudly instead of
// diverging from encoding/json.
package strictjson

import (
	"bytes"
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

// Decode decodes contents into target, which must be a non-nil
// pointer to a struct. Any trailing data after the single JSON value
// is an error; the trailing check requires io.EOF from a second
// token read, since Decoder.More reports false for a stray closing
// delimiter.
func Decode(contents []byte, target any) error {
	value := reflect.ValueOf(target)
	if value.Kind() != reflect.Pointer || value.IsNil() || value.Elem().Kind() != reflect.Struct {
		return errors.New("strictjson: target must be a non-nil pointer to a struct")
	}
	if string(bytes.TrimSpace(contents)) == "null" {
		return errors.New("strictjson: top-level null is not a data file")
	}
	if err := checkKeys(contents, value.Elem().Type()); err != nil {
		return err
	}
	// checkKeys has already rejected unknown, duplicate and
	// case-variant keys and trailing data; Unmarshal reports any
	// remaining type mismatch.
	return json.Unmarshal(contents, target)
}

// checkKeys walks the token stream against the target type: every
// object key must match a json tag of the corresponding struct
// exactly (case included) and must not repeat within its object.
func checkKeys(contents []byte, typ reflect.Type) error {
	decoder := json.NewDecoder(bytes.NewReader(contents))
	if err := checkValue(decoder, typ); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data after JSON")
	}
	return nil
}

func checkValue(decoder *json.Decoder, typ reflect.Type) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	return checkToken(decoder, token, typ)
}

func checkToken(decoder *json.Decoder, token json.Token, typ reflect.Type) error {
	if implementsUnmarshaler(typ) {
		return fmt.Errorf("strictjson: type %s has a custom unmarshaler, unsupported", typ)
	}
	if token == nil {
		// JSON null decodes to the zero value, but it must not
		// substitute for a fixed-size array: a null alias pair
		// would otherwise become ["", ""] and bypass the exact
		// length check in checkArray. Null stays valid for
		// pointers (including pointers to arrays) and slices.
		if typ.Kind() == reflect.Array {
			return fmt.Errorf("strictjson: expected array for %s, got null", typ)
		}
		return nil
	}
	kind := typ.Kind()
	if kind == reflect.Pointer {
		return checkToken(decoder, token, typ.Elem())
	}
	if kind == reflect.Struct {
		return checkObject(decoder, token, typ)
	}
	if kind == reflect.Slice || kind == reflect.Array {
		return checkArray(decoder, token, typ)
	}
	if delim, ok := token.(json.Delim); ok {
		return fmt.Errorf("strictjson: unexpected %q where %s was expected", delim, typ)
	}
	return nil
}

func checkObject(decoder *json.Decoder, token json.Token, typ reflect.Type) error {
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("strictjson: expected object for %s", typ)
	}
	fields, err := jsonFields(typ)
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return err
		}
		// The decoder guarantees string keys; this branch is
		// defensive and unreachable with valid token streams.
		key, ok := keyToken.(string)
		if !ok {
			return fmt.Errorf("strictjson: object key is not a string in %s", typ)
		}
		field, ok := fields[key]
		if !ok {
			return fmt.Errorf("strictjson: unknown or misspelled field %q in %s", key, typ)
		}
		if seen[key] {
			return fmt.Errorf("strictjson: duplicate field %q in %s", key, typ)
		}
		seen[key] = true
		if err := checkValue(decoder, field); err != nil {
			return err
		}
	}
	return consumeClose(decoder, '}')
}

func checkArray(decoder *json.Decoder, token json.Token, typ reflect.Type) error {
	if delim, ok := token.(json.Delim); !ok || delim != '[' {
		return fmt.Errorf("strictjson: expected array of %s", typ.Elem())
	}
	count := 0
	for decoder.More() {
		if err := checkValue(decoder, typ.Elem()); err != nil {
			return err
		}
		count++
	}
	if err := consumeClose(decoder, ']'); err != nil {
		return err
	}
	// encoding/json silently truncates or zero-pads fixed-size
	// arrays; a manifest alias pair must have exactly two elements.
	if typ.Kind() == reflect.Array && count != typ.Len() {
		return fmt.Errorf("strictjson: array %s has %d elements, want exactly %d", typ, count, typ.Len())
	}
	return nil
}

func consumeClose(decoder *json.Decoder, want json.Delim) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	// More() returning false guarantees the matching close
	// delimiter; this branch is defensive and unreachable with
	// valid token streams.
	if delim, ok := token.(json.Delim); !ok || delim != want {
		return fmt.Errorf("strictjson: expected %q to close value", want)
	}
	return nil
}

// jsonFields maps exact json key names to field types. A field
// without a tag name uses its Go name, matching encoding/json.
func jsonFields(typ reflect.Type) (map[string]reflect.Type, error) {
	fields := make(map[string]reflect.Type, typ.NumField())
	for i := range typ.NumField() {
		field := typ.Field(i)
		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}
		if field.Anonymous {
			return nil, fmt.Errorf("strictjson: embedded field %s in %s is unsupported", field.Name, typ)
		}
		if !field.IsExported() {
			continue
		}
		if implementsUnmarshaler(field.Type) {
			return nil, fmt.Errorf("strictjson: field %s in %s has a custom unmarshaler, unsupported", field.Name, typ)
		}
		name, _, _ := strings.Cut(tag, ",")
		if name == "" {
			name = field.Name
		}
		if _, duplicate := fields[name]; duplicate {
			return nil, fmt.Errorf("strictjson: duplicate json field name %q in %s", name, typ)
		}
		fields[name] = field.Type
	}
	return fields, nil
}

var (
	unmarshalerType     = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
	textUnmarshalerType = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()
)

// implementsUnmarshaler reports whether typ or a pointer to it
// customizes JSON decoding, directly or through text unmarshaling.
// Such types can silently rewrite a document, so they are outside
// the supported plain-data shapes at any position: top level, field,
// or slice/array element.
func implementsUnmarshaler(typ reflect.Type) bool {
	return typ.Implements(unmarshalerType) || reflect.PointerTo(typ).Implements(unmarshalerType) ||
		typ.Implements(textUnmarshalerType) || reflect.PointerTo(typ).Implements(textUnmarshalerType)
}
