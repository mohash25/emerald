package document

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"emerald/internal/metadata"
)

// loadSingle hydrates a Single from the shared tabSingles rows. With no rows,
// it falls back to the same defaults as Frappe's new_doc path.
func loadSingle(ctx context.Context, tx *sql.Tx, meta metadata.StoredDocType, forUpdate bool, actor, requestedName string) (Document, error) {
	if meta.IsChild || meta.Virtual {
		return nil, ErrUnsupportedDocType
	}
	query := `SELECT "field", "value" FROM "tabSingles" WHERE "doctype" = $1 ORDER BY "field"`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, query, meta.Name)
	if err != nil {
		return nil, fmt.Errorf("load Single %q: %w", meta.Name, err)
	}
	defer rows.Close()

	values := make(map[string]*string)
	for rows.Next() {
		var field string
		var value sql.NullString
		if err := rows.Scan(&field, &value); err != nil {
			return nil, fmt.Errorf("scan Single %q: %w", meta.Name, err)
		}
		if value.Valid {
			text := value.String
			values[field] = &text
		} else {
			values[field] = nil
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read Single %q: %w", meta.Name, err)
	}
	if len(values) == 0 {
		return newSingleDocument(meta, actor)
	}

	doc := Document{
		"doctype":     meta.Name,
		"name":        requestedName,
		"owner":       nil,
		"creation":    nil,
		"modified":    nil,
		"modified_by": nil,
		"docstatus":   int64(0),
		"idx":         int64(0),
	}
	fields := make(map[string]metadata.StoredField, len(meta.Fields))
	for _, field := range meta.Fields {
		if field.IsDataField() && !field.Virtual {
			fields[field.Name] = field
			doc[field.Name] = nil
		}
	}
	// Frappe keeps stored values as text for fields without a numeric fixer.
	// A missing name row retains the request alias for this nonempty row set.
	for name, raw := range values {
		switch name {
		case "doctype":
			continue
		case "docstatus":
			value, err := metadata.ParseSingleStoredValue(metadata.StoredField{Name: name, Type: "Int"}, raw)
			if err != nil {
				return nil, fmt.Errorf("%w: Single %q field %q: %v", ErrInvalidDocument, meta.Name, name, err)
			}
			if value == nil {
				value = int64(0)
			}
			doc[name] = value
			continue
		case "idx":
			if raw != nil {
				doc[name] = *raw
			}
			continue
		case "name":
			if raw != nil {
				doc["name"] = *raw
			}
			continue
		}
		if field, ok := fields[name]; ok {
			value, err := metadata.ParseSingleStoredValue(field, raw)
			if err != nil {
				return nil, fmt.Errorf("%w: Single %q field %q: %v", ErrInvalidDocument, meta.Name, name, err)
			}
			doc[name] = value
			continue
		}
		if raw != nil {
			doc[name] = *raw
		} else {
			doc[name] = nil
		}
	}
	for _, field := range meta.Fields {
		// Frappe's _fix_numeric_types sets a missing Check to zero after load.
		if field.Type == "Check" && !field.Virtual && doc[field.Name] == nil {
			doc[field.Name] = int64(0)
		}
	}
	doc["doctype"] = meta.Name
	return doc, nil
}

// newSingleDocument provides Frappe's new_doc defaults for an uninitialized Single.
func newSingleDocument(meta metadata.StoredDocType, actor string) (Document, error) {
	doc := Document{
		"doctype":     meta.Name,
		"name":        meta.Name,
		"owner":       nil,
		"creation":    nil,
		"modified":    nil,
		"modified_by": nil,
		"docstatus":   int64(0),
		"idx":         int64(0),
	}
	if actor != "" {
		doc["owner"] = actor
	} else {
		doc["owner"] = nil
	}
	now := time.Now().UTC()
	for _, field := range meta.Fields {
		if !field.IsDataField() || field.Virtual {
			continue
		}
		value, err := metadata.SingleDocumentDefault(field, meta.TitleField, actor, now)
		if err != nil {
			return nil, fmt.Errorf("%w: Single %q field %q: %v", ErrInvalidMetadata, meta.Name, field.Name, err)
		}
		doc[field.Name] = value
	}
	return doc, nil
}
