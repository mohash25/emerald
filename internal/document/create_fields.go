package document

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"emerald/internal/database/postgres"
	"emerald/internal/metadata"
)

// Currency uses the same default width and scale as schema sync. Validate
// the literal before insertion so PostgreSQL never silently rounds it.
var currencyLiteral = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,11})(\.[0-9]{1,9})?$`)

// buildInsertFields builds the writable field bindings and applies defaults and required-field rules.
func buildInsertFields(meta metadata.StoredDocType, properties metadata.InsertProperties, access CreateAccess, input map[string]json.RawMessage) ([]string, []any, error) {
	columns := make([]string, 0, len(input))
	values := make([]any, 0, len(input))
	known := make(map[string]bool, len(meta.Fields))
	for _, field := range meta.Fields {
		if field.IsLayout() {
			continue
		}
		if field.Virtual {
			return nil, nil, fmt.Errorf("%w: field %q", ErrUnsupportedDocType, field.Name)
		}
		known[field.Name] = true
		if field.IsTable() {
			continue
		}
		raw, supplied := input[field.Name]
		if supplied && field.PermLevel != 0 && !slices.Contains(access.PermLevels, field.PermLevel) {
			if !access.DiscardRestrictedFields {
				return nil, nil, fmt.Errorf("%w: field %q", ErrCreatePermissionDenied, field.Name)
			}
			// Frappe resets restricted parent inputs to the field default.
			supplied = false
		}
		if !supplied || string(raw) == "null" {
			// Frappe's static Select default is the first option. Other
			// omitted values can use their PostgreSQL column defaults.
			option, hasDefault := selectDefault(field)
			if !hasDefault {
				if properties.Required[field.Name] && field.Type != "Check" {
					return nil, nil, fmt.Errorf("%w: %q", ErrMandatoryField, field.Name)
				}
				continue
			}
			raw, _ = json.Marshal(option)
		}

		value, err := parseFieldValue(field, raw)
		if err != nil {
			return nil, nil, fmt.Errorf("field %q: %w", field.Name, err)
		}
		if text, isText := value.(string); properties.Required[field.Name] && (value == nil || (isText && strings.TrimSpace(text) == "")) {
			return nil, nil, fmt.Errorf("%w: %q", ErrMandatoryField, field.Name)
		}
		column, err := postgres.QuoteIdentifier(field.Name)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %v", ErrInvalidMetadata, err)
		}
		columns = append(columns, column)
		values = append(values, value)
	}
	for name := range input {
		// Frappe's resource route chooses the DocType and ignores the body key.
		if name != "doctype" && !known[name] {
			return nil, nil, fmt.Errorf("%w: field %q is not writable", ErrInvalidRequest, name)
		}
	}
	return columns, values, nil
}

// selectDefault returns the first option of a Select field when it has a usable option list.
func selectDefault(field metadata.StoredField) (string, bool) {
	if field.Type != "Select" || field.Options == "" || field.Options == "[Select]" || field.Options == "Loading..." {
		return "", false
	}
	first, _, _ := strings.Cut(field.Options, "\n")
	return first, true
}

// parseFieldValue decodes one supplied value according to its DocField type.
func parseFieldValue(field metadata.StoredField, raw json.RawMessage) (any, error) {
	switch field.Type {
	case "Data", "Link", "Select", "Text", "Small Text", "Long Text", "Date":
		var text string
		if err := json.Unmarshal(raw, &text); err != nil || strings.ContainsRune(text, '\x00') {
			return nil, ErrInvalidRequest
		}
		if (field.Type == "Data" || field.Type == "Link" || field.Type == "Select") && utf8.RuneCountInString(text) > 140 {
			return nil, ErrInvalidRequest
		}
		if field.Type == "Select" && strings.TrimSpace(text) != "" && field.Options != "" {
			text = strings.TrimSpace(text)
			if !slices.Contains(strings.Split(field.Options, "\n"), text) {
				return nil, ErrInvalidSelect
			}
		}
		if field.Type == "Date" && text != "" {
			if _, err := time.Parse(time.DateOnly, text); err != nil {
				return nil, ErrInvalidRequest
			}
		}
		if field.Type == "Date" && text == "" {
			return nil, nil
		}
		return text, nil
	case "Int", "Check":
		if field.Type == "Check" {
			switch string(raw) {
			case "true":
				return int32(1), nil
			case "false":
				return int32(0), nil
			}
		}
		var number json.Number
		if err := json.Unmarshal(raw, &number); err != nil {
			return nil, ErrInvalidRequest
		}
		value, err := strconv.ParseInt(number.String(), 10, 32)
		if err != nil || (field.Type == "Check" && value != 0 && value != 1) {
			return nil, ErrInvalidRequest
		}
		return int32(value), nil
	case "Currency":
		var number json.Number
		if err := json.Unmarshal(raw, &number); err != nil || !currencyLiteral.MatchString(number.String()) {
			return nil, ErrInvalidRequest
		}
		return number.String(), nil
	case "JSON":
		if json.Valid(raw) {
			return string(raw), nil
		}
		return nil, ErrInvalidRequest
	default:
		return nil, fmt.Errorf("%w: field type %q", ErrUnsupportedDocType, field.Type)
	}
}
