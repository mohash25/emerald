package metadata

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// TestRawDocTypeRoundTripPreservesUnknownValues verifies that raw metadata retains unknown keys and exact values.
func TestRawDocTypeRoundTripPreservesUnknownValues(t *testing.T) {
	input := []byte(`{
		"doctype":"DocType",
		"unknown_top":{"large":9007199254740993123456789,"decimal":1.2300,"null":null,"items":[true,{},"text"]},
		"fields":[
			{"fieldname":"second","unknown_field":{"value":-0.000100,"missing_is_not_null":false}},
			{"fieldname":"first","explicit_null":null}
		],
		"field_order":["first","second"],
		"absent_property_example":"present"
	}`)

	docType, err := ParseDocType(input)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := docType.Fields()
	if err != nil {
		t.Fatal(err)
	}
	fieldOrder, err := docType.FieldOrder()
	if err != nil {
		t.Fatal(err)
	}
	if got := fieldName(t, fields[0]); got != "second" {
		t.Fatalf("physical field order changed: first field is %q", got)
	}
	if !reflect.DeepEqual(fieldOrder, []string{"first", "second"}) {
		t.Fatalf("field_order changed: %v", fieldOrder)
	}

	encoded, err := docType.Encode()
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, input, encoded)
	if !bytes.Contains(encoded, []byte("9007199254740993123456789")) {
		t.Fatal("large integer was changed during round trip")
	}
	if !bytes.Contains(encoded, []byte("1.2300")) || !bytes.Contains(encoded, []byte("-0.000100")) {
		t.Fatal("decimal number spelling was changed during round trip")
	}
	if bytes.Contains(encoded, []byte(`"absent_property_example":null`)) {
		t.Fatal("an absent property was introduced as null")
	}
}

// TestRawDocTypeRejectsInvalidObjects checks rejection of malformed or unsupported JSON shapes.
func TestRawDocTypeRejectsInvalidObjects(t *testing.T) {
	for _, input := range []string{`null`, `[]`, `"value"`, `42`, `true`, ``, `{} {}`} {
		t.Run(input, func(t *testing.T) {
			if _, err := ParseDocType([]byte(input)); err == nil {
				t.Fatalf("ParseDocType(%q) succeeded, expected an error", input)
			}
		})
	}

	for _, input := range []string{`{"fields":null}`, `{"fields":[null]}`, `{"field_order":null}`, `{"field_order":[1]}`} {
		docType, err := ParseDocType([]byte(input))
		if err != nil {
			t.Fatalf("ParseDocType(%q): %v", input, err)
		}
		if _, err := docType.Fields(); err == nil && bytes.Contains([]byte(input), []byte(`"fields"`)) {
			t.Errorf("Fields accepted invalid array in %q", input)
		}
		if _, err := docType.FieldOrder(); err == nil && bytes.Contains([]byte(input), []byte(`"field_order"`)) {
			t.Errorf("FieldOrder accepted invalid array in %q", input)
		}
	}
}

// TestDocTypeErrorsPreserveContextAndCause checks JSON path context and wrapped errors.
func TestDocTypeErrorsPreserveContextAndCause(t *testing.T) {
	// Assert the operation, JSON path, and wrapped cause on a metadata error.
	check := func(err error, operation, path string, cause error) {
		t.Helper()
		wrapped := fmt.Errorf("load fixture: %w", err)
		var metadataError *DocTypeError
		if !errors.As(wrapped, &metadataError) || metadataError.Operation != operation || metadataError.Path != path {
			t.Fatalf("want %s at %s, got %v", operation, path, wrapped)
		}
		if cause != nil && !errors.Is(wrapped, cause) {
			t.Fatalf("want cause %v, got %v", cause, wrapped)
		}
	}

	for _, input := range []string{"null", "[]", "true"} {
		_, err := ParseDocType([]byte(input))
		check(err, "ParseDocType", "$", ErrInvalidShape)
	}
	_, err := ParseDocType([]byte(`{"fields":!}`))
	check(err, "ParseDocType", "$", nil)
	var syntax *json.SyntaxError
	if !errors.As(fmt.Errorf("load fixture: %w", err), &syntax) || !strings.Contains(err.Error(), fmt.Sprintf("byte %d", syntax.Offset)) {
		t.Fatalf("want a wrapped syntax error with its byte offset, got %v", err)
	}

	var zero DocType
	_, err = zero.Fields()
	check(err, "Fields", "$.fields", ErrUninitializedDocType)
	_, err = zero.FieldOrder()
	check(err, "FieldOrder", "$.field_order", ErrUninitializedDocType)
	_, err = zero.Encode()
	check(err, "Encode", "$", ErrUninitializedDocType)

	docType, err := ParseDocType([]byte(`{"field_order":["first",null]}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = docType.Fields()
	check(err, "Fields", "$.fields", ErrMissingProperty)
	_, err = docType.FieldOrder()
	check(err, "FieldOrder", "$.field_order[1]", ErrInvalidShape)

	invalid := &DocType{properties: map[string]json.RawMessage{"fields": json.RawMessage("!")}}
	_, err = invalid.Encode()
	check(err, "Encode", "$", nil)
	var marshalError *json.MarshalerError
	if !errors.As(err, &marshalError) {
		t.Fatalf("want the JSON encoder's cause, got %v", err)
	}
}

// TestFieldOrderRejectsNullAndPreservesRawValue checks validation of the field order without losing its stored representation.
func TestFieldOrderRejectsNullAndPreservesRawValue(t *testing.T) {
	input := []byte(`{"doctype":"DocType","fields":[],"field_order":["first",null,"third"]}`)
	docType, err := ParseDocType(input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docType.FieldOrder(); err == nil {
		t.Fatal("FieldOrder accepted a null item as an empty string")
	}
	encoded, err := docType.Encode()
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, input, encoded)
	if !bytes.Contains(encoded, []byte(`"field_order":["first",null,"third"]`)) {
		t.Fatalf("encode changed raw invalid field_order: %s", encoded)
	}
}

// TestPinnedTodoDocTypeRoundTrip verifies preservation of the pinned ToDo definition and its distinct field orders.
func TestPinnedTodoDocTypeRoundTrip(t *testing.T) {
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not find test source location")
	}
	path := os.Getenv("EMERALD_M2_TODO_JSON")
	if path == "" {
		path = filepath.Join(filepath.Dir(currentFile), "..", "..", "reference", "frappe", "frappe", "desk", "doctype", "todo", "todo.json")
	}
	original, err := os.ReadFile(path)
	if err != nil {
		if os.Getenv("EMERALD_M2_TODO_JSON") != "" {
			t.Fatalf("read pinned Frappe fixture: %v", err)
		}
		t.Skipf("pinned Frappe fixture is unavailable: %v", err)
	}

	hash := sha256.Sum256(original)
	if got := hex.EncodeToString(hash[:]); got != "276c8951458e91319a8f1c909ef8bb4a9cdffa9d6b6461d127571fb53fd6016f" {
		t.Fatalf("unexpected pinned ToDo fixture hash: %s", got)
	}

	docType, err := ParseDocType(original)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := docType.Fields()
	if err != nil {
		t.Fatal(err)
	}
	fieldOrder, err := docType.FieldOrder()
	if err != nil {
		t.Fatal(err)
	}
	physicalNames := make([]string, len(fields))
	for index, field := range fields {
		physicalNames[index] = fieldName(t, field)
	}
	if indexOf(physicalNames, "allocated_to") < indexOf(physicalNames, "description_section") {
		t.Fatal("pinned ToDo physical fields unexpectedly already match field_order")
	}
	if indexOf(fieldOrder, "allocated_to") > indexOf(fieldOrder, "description_section") {
		t.Fatal("pinned ToDo field_order did not retain its independent position")
	}

	encoded, err := docType.Encode()
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, original, encoded)
}

// fieldName extracts a field's identity from its raw test fixture.
func fieldName(t *testing.T, field json.RawMessage) string {
	t.Helper()
	var properties struct {
		Fieldname string `json:"fieldname"`
	}
	if err := json.Unmarshal(field, &properties); err != nil {
		t.Fatal(err)
	}
	return properties.Fieldname
}

// indexOf finds a fixture value's position, or returns minus one when absent.
func indexOf(values []string, target string) int {
	for index, value := range values {
		if value == target {
			return index
		}
	}
	return -1
}

// assertJSONEqual compares decoded JSON while retaining exact numeric literals.
func assertJSONEqual(t *testing.T, expected, actual []byte) {
	t.Helper()
	// Decode comparison data without rounding large JSON numbers.
	decode := func(data []byte) any {
		t.Helper()
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			t.Fatalf("unexpected trailing JSON: %v", err)
		}
		return value
	}
	if !reflect.DeepEqual(decode(expected), decode(actual)) {
		t.Fatalf("JSON values changed during round trip\nexpected: %s\nactual:   %s", expected, actual)
	}
}
