package document

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"

	"emerald/internal/metadata"
)

type childLink struct {
	parent     string
	parentType string
	field      string
	index      int
}

const childRowsWhere = ` WHERE "parent" = $1 AND "parenttype" = $2 AND "parentfield" = $3`

// saveChildren synchronizes supplied Table fields within the parent's transaction.
// Existing names are accepted only from the current parent and field.
func saveChildren(ctx context.Context, tx *sql.Tx, meta metadata.StoredDocType, parent, actor string, required map[string]bool, access CreateAccess, input map[string]json.RawMessage, insert bool) error {
	for _, field := range meta.Fields {
		if !field.IsTable() {
			continue
		}
		if field.Type != "Table" || field.Virtual {
			return ErrUnsupportedDocType
		}
		raw, supplied := input[field.Name]
		if supplied && (field.Masked || (field.PermLevel != 0 && !slices.Contains(access.PermLevels, field.PermLevel))) {
			if insert && (field.Masked || !access.DiscardRestrictedFields) {
				return ErrCreatePermissionDenied
			}
			supplied = false
		}
		if !supplied && !required[field.Name] {
			continue
		}
		child, err := metadata.LoadDocType(ctx, tx, field.Options)
		if err != nil {
			return err
		}
		if !child.IsChild || child.Single || child.Virtual || slices.ContainsFunc(child.Fields, metadata.StoredField.IsTable) {
			return ErrUnsupportedDocType
		}
		link := childLink{parent: parent, parentType: meta.Name, field: field.Name}
		if err := saveChildTable(ctx, tx, child, link, actor, access, raw, supplied, required[field.Name]); err != nil {
			return fmt.Errorf("save child table %q: %w", field.Name, err)
		}
	}
	return nil
}

// saveChildTable reconciles one submitted child collection with its stored rows in the parent's transaction.
func saveChildTable(ctx context.Context, tx *sql.Tx, meta metadata.StoredDocType, link childLink, actor string, access CreateAccess, raw json.RawMessage, supplied, required bool) error {
	relation := []any{link.parent, link.parentType, link.field}
	current, err := queryDocuments(ctx, tx, meta.Name, "SELECT * FROM "+meta.Table+childRowsWhere, relation...)
	if err != nil {
		return err
	}
	if !supplied {
		// An omitted Table field retains its saved rows. A supplied empty
		// collection requests removal of every row.
		if required && len(current) == 0 {
			return ErrMandatoryField
		}
		return nil
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return ErrInvalidRequest
	}
	if required && len(rows) == 0 {
		return ErrMandatoryField
	}
	properties, err := metadata.LoadInsertProperties(ctx, tx, meta.Name)
	if err != nil {
		return err
	}
	if properties.Autoname != "" && properties.Autoname != "hash" {
		return ErrUnsupportedDocType
	}
	// A submitted name must belong to this parent and field, and may appear
	// only once. Names left over after processing are the rows to remove.
	remaining := make(map[string]Document, len(current))
	for _, row := range current {
		remaining[row["name"].(string)] = row
	}
	for index, input := range rows {
		if input == nil {
			return ErrInvalidRequest
		}
		var name string
		if raw, exists := input["name"]; exists {
			if err := json.Unmarshal(raw, &name); err != nil {
				return ErrInvalidRequest
			}
			delete(input, "name")
		}
		link.index = index + 1
		if name == "" {
			columns, values, err := buildInsertFields(meta, properties, access, input)
			if err != nil {
				return err
			}
			if _, err := insertDocument(ctx, tx, meta, actor, columns, values, &link, ""); err != nil {
				return err
			}
			continue
		}
		row, exists := remaining[name]
		if !exists {
			return ErrInvalidRequest
		}
		delete(remaining, name)
		if _, err := saveDocumentFields(ctx, tx, meta, properties, row, UpdateAccess{PermLevels: access.PermLevels}, actor, name, input); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE "+meta.Table+` SET "idx" = $4`+childRowsWhere+` AND "name" = $5`,
			link.parent, link.parentType, link.field, link.index, name); err != nil {
			return err
		}
	}
	for name := range remaining {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+meta.Table+childRowsWhere+` AND "name" = $4`,
			link.parent, link.parentType, link.field, name); err != nil {
			return err
		}
	}
	return nil
}
