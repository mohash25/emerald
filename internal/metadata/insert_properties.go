package metadata

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// InsertProperties holds the document naming and required-field rules from a
// registered DocType source definition.
type InsertProperties struct {
	Autoname string
	ReadOnly bool
	Required map[string]bool
}

// LoadInsertProperties reads the rules not needed by the document reader.
// The caller loads these alongside base field metadata in its transaction.
func LoadInsertProperties(ctx context.Context, tx *sql.Tx, name string) (InsertProperties, error) {
	raw, err := loadDocTypeSource(ctx, tx, name)
	if err != nil {
		return InsertProperties{}, err
	}
	var source struct {
		Autoname string `json:"autoname"`
		ReadOnly int    `json:"read_only"`
		Fields   []struct {
			Name     string `json:"fieldname"`
			Required int    `json:"reqd"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		return InsertProperties{}, fmt.Errorf("%w: decode source for %q: %w", ErrInvalidMetadata, name, err)
	}
	properties := InsertProperties{Autoname: source.Autoname, ReadOnly: source.ReadOnly != 0, Required: make(map[string]bool)}
	for _, field := range source.Fields {
		if field.Required == 1 {
			properties.Required[field.Name] = true
		}
	}
	return properties, nil
}

// IsLayout reports whether the field describes a layout boundary.
func (field StoredField) IsLayout() bool {
	switch field.Type {
	case "Section Break", "Column Break", "Tab Break":
		return true
	default:
		return false
	}
}
