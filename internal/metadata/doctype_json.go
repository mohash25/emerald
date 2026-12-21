package metadata

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

var (
	// ErrMissingProperty marks a required raw DocType property that is absent.
	ErrMissingProperty = errors.New("missing property")
	// ErrUninitializedDocType marks a nil or zero-value DocType receiver.
	ErrUninitializedDocType = errors.New("uninitialized DocType")
	// ErrInvalidShape marks valid JSON whose value does not have the expected shape.
	ErrInvalidShape = errors.New("invalid JSON shape")
)

// DocTypeError adds the operation and JSON path around a codec failure.
// Cause remains available through Unwrap for errors.Is and errors.As.
type DocTypeError struct {
	// Operation names the API operation that failed.
	Operation string
	// Path identifies the JSON value involved, using paths such as $.fields[0].
	Path string
	// Cause is the underlying validation, parsing, or encoding error.
	Cause error
}

// Error returns the operation, JSON path, and underlying failure.
func (err *DocTypeError) Error() string {
	if err == nil {
		return "<nil>"
	}
	if syntax, ok := err.Cause.(*json.SyntaxError); ok {
		return fmt.Sprintf("%s at %s (byte %d): %v", err.Operation, err.Path, syntax.Offset, syntax)
	}
	return fmt.Sprintf("%s at %s: %v", err.Operation, err.Path, err.Cause)
}

// Unwrap returns the underlying failure for errors.Is and errors.As.
func (err *DocTypeError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Cause
}

// DocType stores a raw DocType JSON object without interpreting its properties.
// Its JSON values remain raw so unknown values and large numbers survive a
// round trip without conversion through floating point.
type DocType struct {
	properties map[string]json.RawMessage
}

// ParseDocType parses one JSON object as raw DocType metadata.
func ParseDocType(data []byte) (*DocType, error) {
	if !isJSONObject(data) && json.Valid(data) {
		return nil, invalidShape("ParseDocType", "$", "an object")
	}
	// Defer decoding each property until a caller requests it. This
	// retains unfamiliar values and their original numeric precision.
	var properties map[string]json.RawMessage
	if err := json.Unmarshal(data, &properties); err != nil {
		return nil, docTypeError("ParseDocType", "$", err)
	}
	return &DocType{properties: properties}, nil
}

// Encode serializes the DocType object while retaining raw property values.
// Object key order and insignificant JSON whitespace may change.
func (docType *DocType) Encode() ([]byte, error) {
	if docType == nil || docType.properties == nil {
		return nil, docTypeError("Encode", "$", ErrUninitializedDocType)
	}
	data, err := json.Marshal(docType.properties)
	if err != nil {
		return nil, docTypeError("Encode", "$", err)
	}
	return data, nil
}

// Fields returns the physical fields array in its stored order.
// Each field remains a raw JSON object so all of its properties are preserved.
func (docType *DocType) Fields() ([]json.RawMessage, error) {
	if docType == nil || docType.properties == nil {
		return nil, docTypeError("Fields", "$.fields", ErrUninitializedDocType)
	}
	data, exists := docType.properties["fields"]
	if !exists {
		return nil, docTypeError("Fields", "$.fields", ErrMissingProperty)
	}
	if !isJSONArray(data) {
		return nil, invalidShape("Fields", "$.fields", "an array of objects")
	}
	var fields []json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, docTypeError("Fields", "$.fields", err)
	}
	for index, field := range fields {
		if !isJSONObject(field) {
			return nil, invalidShape("Fields", fmt.Sprintf("$.fields[%d]", index), "an object")
		}
	}
	return fields, nil
}

// FieldOrder returns field_order separately from the physical fields array.
// Frappe can use this property to produce an effective order at runtime.
func (docType *DocType) FieldOrder() ([]string, error) {
	if docType == nil || docType.properties == nil {
		return nil, docTypeError("FieldOrder", "$.field_order", ErrUninitializedDocType)
	}
	data, exists := docType.properties["field_order"]
	if !exists {
		return nil, docTypeError("FieldOrder", "$.field_order", ErrMissingProperty)
	}
	if !isJSONArray(data) {
		return nil, invalidShape("FieldOrder", "$.field_order", "an array of strings")
	}
	var values []json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, docTypeError("FieldOrder", "$.field_order", err)
	}
	// Go’s JSON decoder accepts null in a string destination. Check the
	// token before decoding so every field_order entry is actually a string.
	order := make([]string, len(values))
	for index, value := range values {
		trimmed := bytes.TrimSpace(value)
		if len(trimmed) == 0 || trimmed[0] != '"' {
			return nil, invalidShape("FieldOrder", fmt.Sprintf("$.field_order[%d]", index), "a string")
		}
		if err := json.Unmarshal(value, &order[index]); err != nil {
			return nil, docTypeError("FieldOrder", fmt.Sprintf("$.field_order[%d]", index), err)
		}
	}
	return order, nil
}

// docTypeError attaches the operation and JSON path to a metadata failure.
func docTypeError(operation, path string, cause error) error {
	return &DocTypeError{Operation: operation, Path: path, Cause: cause}
}

// invalidShape identifies a metadata value with the wrong JSON shape.
func invalidShape(operation, path, expected string) error {
	return docTypeError(operation, path, fmt.Errorf("%w: expected %s", ErrInvalidShape, expected))
}

// isJSONArray checks whether a raw value starts with an array after leading whitespace.
func isJSONArray(data json.RawMessage) bool {
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) > 0 && trimmed[0] == '['
}

// isJSONObject checks whether a raw value starts with an object after leading whitespace.
func isJSONObject(data json.RawMessage) bool {
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) > 0 && trimmed[0] == '{'
}
