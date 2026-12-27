package metadata

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"emerald/internal/database/postgres"
)

var (
	// ErrInvalidMetadata reports ambiguous field metadata or an unsafe table identifier.
	ErrInvalidMetadata = errors.New("invalid DocType metadata")
	// ErrUnknownDocType reports a DocType absent from the site's catalog.
	ErrUnknownDocType = errors.New("DocType not found")
)

// StoredDocType describes the base metadata for a DocType in the site database.
type StoredDocType struct {
	Name  string
	Table string // Validated and quoted for direct use as a SQL identifier.

	IsChild    bool
	Virtual    bool
	Single     bool
	TitleField string
	Fields     []StoredField // Stored DocField rows in idx order.
}

// StoredField describes a DocField row. For table fields, Options names the child DocType.
type StoredField struct {
	Name      string
	Type      string
	Options   string
	PermLevel int
	Virtual   bool
	Masked    bool
	Default   json.RawMessage
}

// IsTable reports whether this field holds child documents.
func (field StoredField) IsTable() bool {
	return field.Type == "Table" || field.Type == "Table MultiSelect"
}

// LoadDocType reads base DocType metadata using the caller's site transaction.
// It uses the same snapshot as parent and child row reads.
func LoadDocType(ctx context.Context, tx *sql.Tx, name string) (StoredDocType, error) {
	table, err := postgres.QuoteIdentifier("tab" + name)
	if err != nil {
		return StoredDocType{}, fmt.Errorf("%w: DocType %q: %v", ErrInvalidMetadata, name, err)
	}
	meta := StoredDocType{Name: name, Table: table}
	var child, virtual, single int
	err = tx.QueryRowContext(ctx, `
SELECT COALESCE("istable", 0), COALESCE("is_virtual", 0), COALESCE("issingle", 0)
FROM "tabDocType" WHERE "name" = $1`, name).Scan(&child, &virtual, &single)
	if errors.Is(err, sql.ErrNoRows) {
		return StoredDocType{}, fmt.Errorf("%w: %q", ErrUnknownDocType, name)
	}
	if err != nil {
		return StoredDocType{}, fmt.Errorf("resolve DocType %q: %w", name, err)
	}
	meta.IsChild, meta.Virtual, meta.Single = child != 0, virtual != 0, single != 0

	// DocField rows are children of the DocType record. Match the whole
	// relationship so a shared parent name cannot bring in unrelated fields.
	rows, err := tx.QueryContext(ctx, `
SELECT "fieldname", "fieldtype", COALESCE("options", ''), COALESCE("permlevel", 0),
       COALESCE("is_virtual", 0), COALESCE("mask", 0)
FROM "tabDocField"
WHERE "parent" = $1 AND "parenttype" = 'DocType' AND "parentfield" = 'fields'
ORDER BY "idx"`, name)
	if err != nil {
		return StoredDocType{}, fmt.Errorf("query fields for %q: %w", name, err)
	}
	defer rows.Close()

	// Duplicate field names would make a field’s permission level ambiguous.
	seen := make(map[string]bool)
	for rows.Next() {
		var field StoredField
		var virtual, masked int
		if err := rows.Scan(&field.Name, &field.Type, &field.Options, &field.PermLevel, &virtual, &masked); err != nil {
			return StoredDocType{}, fmt.Errorf("scan fields for %q: %w", name, err)
		}
		if strings.TrimSpace(field.Name) == "" || seen[field.Name] || field.PermLevel < 0 {
			return StoredDocType{}, fmt.Errorf("%w: field %q in %q", ErrInvalidMetadata, field.Name, name)
		}
		seen[field.Name] = true
		field.Virtual, field.Masked = virtual != 0, masked != 0
		meta.Fields = append(meta.Fields, field)
	}
	if err := rows.Err(); err != nil {
		return StoredDocType{}, fmt.Errorf("read fields for %q: %w", name, err)
	}
	if err := rows.Close(); err != nil {
		return StoredDocType{}, fmt.Errorf("close fields for %q: %w", name, err)
	}
	if meta.Single {
		if err := loadSingleFieldMetadata(ctx, tx, &meta); err != nil {
			return StoredDocType{}, err
		}
	}
	return meta, nil
}

// loadSingleFieldMetadata adds source-only defaults and the configured title
// field used when a Single has no stored rows and new-document defaults apply.
func loadSingleFieldMetadata(ctx context.Context, tx *sql.Tx, meta *StoredDocType) error {
	raw, err := loadDocTypeSource(ctx, tx, meta.Name)
	if err != nil {
		return err
	}
	var source struct {
		TitleField string `json:"title_field"`
		Fields     []struct {
			Name    string          `json:"fieldname"`
			Default json.RawMessage `json:"default"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		return fmt.Errorf("decode Single metadata for %q: %w", meta.Name, err)
	}
	meta.TitleField = source.TitleField
	defaults := make(map[string]json.RawMessage, len(source.Fields))
	for _, field := range source.Fields {
		if len(field.Default) > 0 && string(field.Default) != "null" {
			defaults[field.Name] = append(json.RawMessage(nil), field.Default...)
		}
	}
	for i := range meta.Fields {
		if value, ok := defaults[meta.Fields[i].Name]; ok {
			meta.Fields[i].Default = value
		}
	}
	return nil
}
