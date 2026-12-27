package metadata

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var singleDataFieldTypes = map[string]struct{}{
	"Currency":        {},
	"Int":             {},
	"Long Int":        {},
	"Float":           {},
	"Percent":         {},
	"Check":           {},
	"Small Text":      {},
	"Long Text":       {},
	"Code":            {},
	"Text Editor":     {},
	"Markdown Editor": {},
	"HTML Editor":     {},
	"Date":            {},
	"Datetime":        {},
	"Time":            {},
	"Text":            {},
	"Data":            {},
	"Link":            {},
	"Dynamic Link":    {},
	"Password":        {},
	"Select":          {},
	"Rating":          {},
	"Read Only":       {},
	"Attach":          {},
	"Attach Image":    {},
	"Signature":       {},
	"Color":           {},
	"Barcode":         {},
	"Geolocation":     {},
	"Duration":        {},
	"Icon":            {},
	"Phone":           {},
	"Autocomplete":    {},
	"JSON":            {},
}

var singleNoValueFieldTypes = map[string]struct{}{
	"Section Break":      {},
	"Column Break":       {},
	"Tab Break":          {},
	"Attachment Gallery": {},
	"HTML":               {},
	"Table":              {},
	"Table MultiSelect":  {},
	"Button":             {},
	"Image":              {},
	"Fold":               {},
	"Heading":            {},
	"Vue Component":      {},
}

// IsDataField reports whether the field stores a scalar value in a Single's rows.
func (field StoredField) IsDataField() bool {
	_, ok := singleDataFieldTypes[field.Type]
	return ok
}

// IsNoValueField reports whether the field is display-only or a table reference.
func (field StoredField) IsNoValueField() bool {
	_, ok := singleNoValueFieldTypes[field.Type]
	return ok
}

// SingleDocumentDefault resolves the value Frappe's new_doc path supplies for a
// Single field before any rows are loaded.
func SingleDocumentDefault(field StoredField, titleField, actor string, now time.Time) (any, error) {
	if !field.IsDataField() || field.Virtual {
		return nil, nil
	}
	if titleField != "" && field.Name == titleField {
		return emptySingleDefault(field, true), nil
	}
	raw := bytes.TrimSpace(field.Default)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return emptySingleDefault(field, false), nil
	}
	if !json.Valid(raw) {
		return nil, fmt.Errorf("%w: invalid default for field %q", ErrInvalidMetadata, field.Name)
	}

	var decoded any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("%w: decode default for field %q: %v", ErrInvalidMetadata, field.Name, err)
	}
	switch value := decoded.(type) {
	case nil:
		return emptySingleDefault(field, false), nil
	case map[string]any, []any:
		if field.Type != "JSON" {
			return nil, fmt.Errorf("%w: non-scalar default for field %q", ErrInvalidMetadata, field.Name)
		}
		return value, nil
	case string:
		if value == "" {
			return emptySingleDefault(field, false), nil
		}
		if value == "__user" {
			if actor == "" {
				return nil, nil
			}
			value = actor
		} else if value == "Today" {
			value = now.Format(time.DateOnly)
		} else if strings.HasPrefix(value, ":") {
			return nil, nil
		} else if field.Type == "Datetime" && strings.EqualFold(value, "now") {
			value = now.Format("2006-01-02 15:04:05")
		} else if field.Type == "Time" && strings.EqualFold(value, "now") {
			value = now.Format("15:04:05")
		}
		if field.Type == "JSON" {
			decoder := json.NewDecoder(strings.NewReader(value))
			decoder.UseNumber()
			var decoded any
			if err := decoder.Decode(&decoded); err != nil {
				return nil, fmt.Errorf("%w: decode JSON default for field %q: %v", ErrInvalidMetadata, field.Name, err)
			}
			return decoded, nil
		}
		return ParseSingleStoredValue(field, &value)
	case json.Number:
		text := value.String()
		return ParseSingleStoredValue(field, &text)
	case bool:
		text := "false"
		if value {
			text = "true"
		}
		if field.Type == "Check" {
			if value {
				text = "1"
			} else {
				text = "0"
			}
		}
		return ParseSingleStoredValue(field, &text)
	default:
		text := fmt.Sprint(value)
		return ParseSingleStoredValue(field, &text)
	}
}

func emptySingleDefault(field StoredField, skipSelect bool) any {
	if field.Type == "Check" {
		return int64(0)
	}
	if !skipSelect && field.Type == "Select" {
		if first, ok := firstSelectOption(field.Options); ok {
			return first
		}
	}
	return nil
}

func firstSelectOption(options string) (string, bool) {
	if options == "" || options == "[Select]" || options == "Loading..." {
		return "", false
	}
	first, _, _ := strings.Cut(options, "\n")
	return first, true
}

// SingleStoredDefault resolves the text initialized in tabSingles for a Single
// field. The result follows a saved new document, including zeroes for numeric
// fields that have no static default.
func SingleStoredDefault(field StoredField, titleField, actor string, now time.Time) (*string, error) {
	value, err := SingleDocumentDefault(field, titleField, actor, now)
	if err != nil {
		return nil, err
	}
	if value == nil {
		switch field.Type {
		case "Check", "Int", "Long Int":
			text := "0"
			return &text, nil
		case "Float", "Currency", "Percent":
			text := "0.0"
			return &text, nil
		default:
			return nil, nil
		}
	}
	return encodeSingleValue(field, value)
}

func encodeSingleValue(field StoredField, value any) (*string, error) {
	switch typed := value.(type) {
	case nil:
		return nil, nil
	case string:
		return &typed, nil
	case json.Number:
		text := typed.String()
		return &text, nil
	case int64:
		text := strconv.FormatInt(typed, 10)
		return &text, nil
	case int32:
		text := strconv.FormatInt(int64(typed), 10)
		return &text, nil
	case bool:
		text := "0"
		if typed {
			text = "1"
		}
		return &text, nil
	default:
		data, err := json.Marshal(typed)
		if err != nil {
			return nil, fmt.Errorf("%w: encode default for field %q: %v", ErrInvalidMetadata, field.Name, err)
		}
		text := string(data)
		return &text, nil
	}
}

// ParseSingleStoredValue restores a tabSingles text value according to its field type.
func ParseSingleStoredValue(field StoredField, raw *string) (any, error) {
	if raw == nil {
		return nil, nil
	}
	text := *raw
	switch field.Type {
	case "Check", "Int":
		return parseSingleInteger(text), nil
	case "Float", "Currency", "Percent":
		return parseSingleFloat(text), nil
	default:
		return text, nil
	}
}

// parseSingleInteger follows Frappe cint conversion, including non-boolean Check values.
func parseSingleInteger(text string) int64 {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0
	}
	lower := strings.ToLower(trimmed)
	if lower == "true" || lower == "false" {
		return 0
	}
	if value, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return value
	}
	if number, err := strconv.ParseFloat(trimmed, 64); err == nil {
		return int64(number)
	}
	return 0
}

func parseSingleFloat(text string) json.Number {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return json.Number("0.0")
	}
	if validJSONNumber(trimmed) {
		return json.Number(trimmed)
	}
	number, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
		return json.Number("0.0")
	}
	return json.Number(strconv.FormatFloat(number, 'g', -1, 64))
}

// validJSONNumber accepts only a complete finite JSON numeric token.
func validJSONNumber(text string) bool {
	if text == "" || (text[0] != '-' && (text[0] < '0' || text[0] > '9')) {
		return false
	}
	return json.Valid([]byte(text))
}
