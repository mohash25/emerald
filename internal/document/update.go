package document

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"emerald/internal/database/postgres"
	"emerald/internal/metadata"
)

var (
	// ErrWritePermissionDenied means the actor cannot update the record.
	ErrWritePermissionDenied = errors.New("document write permission denied")
	// ErrStaleDocument means the record changed since the client opened it.
	ErrStaleDocument = errors.New("document has changed since it was opened")
)

// UpdateAccess grants record write access and additional field permission levels.
type UpdateAccess struct {
	Allowed    bool
	PermLevels []int

	// DiscardRestrictedNewFields drops inaccessible inputs on added rows.
	DiscardRestrictedNewFields bool

	// Restrictions also apply to the effective values after an edit.
	Restrictions RecordRestrictions
}

// UpdatePolicy checks write access against the locked, current record.
type UpdatePolicy func(ctx context.Context, tx *sql.Tx, site, actor string, doc Document) (UpdateAccess, error)

// Update saves supplied scalar fields on an existing draft. The current row
// stays locked from the write decision through the save.
func (reader *Reader) Update(ctx context.Context, actor, doctype, name string, policy UpdatePolicy, input map[string]json.RawMessage) (Document, error) {
	if reader == nil || policy == nil {
		return nil, ErrReaderUnavailable
	}
	if ctx == nil || strings.TrimSpace(actor) == "" || actor == "Guest" ||
		strings.TrimSpace(doctype) == "" || strings.TrimSpace(name) == "" || input == nil {
		return nil, ErrInvalidRequest
	}
	tx, err := reader.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	meta, current, err := loadLockedRecord(ctx, tx, doctype, name, actor)
	if err != nil {
		return nil, err
	}
	if meta.Single {
		if name != doctype {
			return nil, ErrNotFound
		}
	}
	access, err := policy(ctx, tx, reader.site, actor, current)
	if err != nil {
		return nil, err
	}
	if !access.Allowed {
		return nil, ErrWritePermissionDenied
	}
	if !meta.Single && fmt.Sprint(current["docstatus"]) != "0" {
		return nil, ErrUnsupportedDocType
	}
	if meta.Single && len(input["modified"]) == 0 {
		return nil, ErrStaleDocument
	}
	if err := checkModified(current["modified"], input["modified"]); err != nil {
		return nil, err
	}
	properties, err := metadata.LoadInsertProperties(ctx, tx, doctype)
	if err != nil {
		return nil, err
	}
	if reader.controllers[doctype] == nil && properties.Autoname != "" && properties.Autoname != "hash" {
		return nil, ErrUnsupportedDocType
	}
	input = maps.Clone(input)
	hooks, err := reader.prepareSave(ctx, tx, doctype, current, access.PermLevels, input)
	if err != nil {
		return nil, err
	}
	var updated Document
	if meta.Single {
		updated, err = saveSingleFields(ctx, tx, meta, properties, current, access, actor, name, input)
	} else {
		updated, err = saveDocumentFields(ctx, tx, meta, properties, current, access, actor, name, input)
	}
	if err != nil {
		return nil, err
	}
	if !access.Restrictions.Allows(updated) {
		return nil, ErrWritePermissionDenied
	}
	var children map[string]metadata.StoredDocType
	if slices.ContainsFunc(meta.Fields, metadata.StoredField.IsTable) {
		childAccess := CreateAccess{PermLevels: access.PermLevels, DiscardRestrictedFields: access.DiscardRestrictedNewFields}
		if err := saveChildren(ctx, tx, meta, name, actor, properties.Required, childAccess, input, false); err != nil {
			return nil, err
		}
		updated, children, err = loadFromDB(ctx, tx, meta, name, actor)
		if err != nil {
			return nil, err
		}
	}
	// Validate the complete saved graph, including tables omitted from the request.
	if err := validateLinks(ctx, tx, meta, updated, children); err != nil {
		return nil, err
	}
	if hooks.AfterSave != nil {
		if err := hooks.AfterSave(updated); err != nil {
			return nil, err
		}
	}
	visible, err := reader.applyReadPermissions(ctx, tx, actor, updated, meta, children)
	if errors.Is(err, ErrPermissionDenied) {
		visible = Document{"doctype": doctype, "name": name}
	} else if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if hooks.AfterCommit != nil {
		hooks.AfterCommit()
	}
	reader.notifyUpdate(ctx, actor, updated, properties.ReadOnly)
	return visible, nil
}

// checkModified compares a client's saved timestamp with the locked row to detect a stale edit.
func checkModified(current any, raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return ErrInvalidRequest
	}
	expected, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		expected, err = time.Parse(time.DateTime, text)
	}
	if err != nil {
		return ErrInvalidRequest
	}
	actual, ok := current.(time.Time)
	if text, isText := current.(string); isText {
		actual, err = time.Parse("2006-01-02 15:04:05.999999", text)
		if err == nil {
			ok = true
		}
	}
	if !ok || !actual.Equal(expected) {
		return ErrStaleDocument
	}
	return nil
}

// saveSingleFields merges the authorized input into the loaded Single and
// atomically replaces its scalar storage rows.
func saveSingleFields(ctx context.Context, tx *sql.Tx, meta metadata.StoredDocType, properties metadata.InsertProperties, current Document, access UpdateAccess, actor, name string, input map[string]json.RawMessage) (Document, error) {
	updated := maps.Clone(current)
	known := map[string]bool{"doctype": true, "name": true, "modified": true, "flags": true}
	for _, field := range meta.Fields {
		if field.IsLayout() || field.Virtual {
			continue
		}
		known[field.Name] = true
		if !field.IsDataField() {
			continue
		}
		raw, supplied := input[field.Name]
		if supplied && !field.Masked && (field.PermLevel == 0 || slices.Contains(access.PermLevels, field.PermLevel)) {
			value, err := updateFieldValue(field, raw)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", field.Name, err)
			}
			updated[field.Name] = value
		}
		if text, ok := updated[field.Name].(string); properties.Required[field.Name] && (updated[field.Name] == nil || (ok && strings.TrimSpace(text) == "")) {
			return nil, fmt.Errorf("%w: %q", ErrMandatoryField, field.Name)
		}
	}
	// Frappe's get_valid_dict persists declared fields and standard metadata
	// only. Unknown legacy tabSingles keys are not carried through a save.
	for key := range input {
		if !known[key] {
			return nil, fmt.Errorf("%w: field %q is not writable", ErrInvalidRequest, key)
		}
	}
	for key := range updated {
		if !known[key] && key != "owner" && key != "creation" && key != "modified_by" && key != "docstatus" && key != "idx" {
			delete(updated, key)
		}
	}
	updated["doctype"], updated["name"] = meta.Name, meta.Name
	updated["modified_by"] = actor
	var modified string
	if err := tx.QueryRowContext(ctx, `SELECT GREATEST(clock_timestamp() AT TIME ZONE 'UTC', $1::timestamp + interval '1 microsecond')::text`, current["modified"]).Scan(&modified); err != nil {
		return nil, err
	}
	updated["modified"] = modified
	if _, err := tx.ExecContext(ctx, `DELETE FROM "tabSingles" WHERE "doctype" = $1`, meta.Name); err != nil {
		return nil, err
	}
	for _, key := range []string{"name", "owner", "creation", "modified", "modified_by", "docstatus", "idx"} {
		if err := insertSingleValue(ctx, tx, meta.Name, key, updated[key]); err != nil {
			return nil, err
		}
	}
	for _, field := range meta.Fields {
		if !field.IsDataField() || field.Virtual {
			continue
		}
		if err := insertSingleValue(ctx, tx, meta.Name, field.Name, updated[field.Name]); err != nil {
			return nil, err
		}
	}
	return updated, nil
}

// insertSingleValue encodes one Single value using Frappe's text storage.
func insertSingleValue(ctx context.Context, tx *sql.Tx, doctype, field string, value any) error {
	var text any
	if value != nil {
		text = fmt.Sprint(value)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO "tabSingles" ("doctype", "field", "value") VALUES ($1, $2, $3)`, doctype, field, text)
	return err
}

// saveDocumentFields writes authorized scalar changes and validates the effective required values.
func saveDocumentFields(ctx context.Context, tx *sql.Tx, meta metadata.StoredDocType, properties metadata.InsertProperties, current Document, access UpdateAccess, actor, name string, input map[string]json.RawMessage) (Document, error) {
	assignments := []string{
		`"modified_by" = $1`,
		`"modified" = GREATEST(clock_timestamp() AT TIME ZONE 'UTC', "modified" + interval '1 microsecond')`,
	}
	args := []any{actor, name}
	known := map[string]bool{"modified": true, "doctype": true, "flags": true}
	for _, field := range meta.Fields {
		if field.IsLayout() || field.Virtual {
			continue
		}
		known[field.Name] = true
		if field.IsTable() {
			continue
		}
		value := current[field.Name]
		raw, supplied := input[field.Name]
		// Frappe restores fields outside the actor's write levels.
		if supplied && !field.Masked && (field.PermLevel == 0 || slices.Contains(access.PermLevels, field.PermLevel)) {
			var err error
			value, err = updateFieldValue(field, raw)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", field.Name, err)
			}
			column, err := postgres.QuoteIdentifier(field.Name)
			if err != nil {
				return nil, ErrInvalidMetadata
			}
			args = append(args, value)
			assignments = append(assignments, fmt.Sprintf("%s = $%d", column, len(args)))
		}
		if text, ok := value.(string); properties.Required[field.Name] && field.Type != "Check" && (value == nil || (ok && strings.TrimSpace(text) == "")) {
			return nil, fmt.Errorf("%w: %q", ErrMandatoryField, field.Name)
		}
	}
	for key := range input {
		if !known[key] {
			return nil, fmt.Errorf("%w: field %q is not writable", ErrInvalidRequest, key)
		}
	}
	query := "UPDATE " + meta.Table + " SET " + strings.Join(assignments, ", ") + ` WHERE "name" = $2 RETURNING *`
	rows, err := queryDocuments(ctx, tx, meta.Name, query, args...)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, ErrInvalidDocument
	}
	return rows[0], nil
}

// updateFieldValue validates and decodes a supplied scalar value for an existing document.
func updateFieldValue(field metadata.StoredField, raw json.RawMessage) (any, error) {
	if string(raw) == "null" {
		switch field.Type {
		case "Int", "Currency", "Check":
			raw = json.RawMessage("0")
		default:
			return nil, nil
		}
	}
	return parseFieldValue(field, raw)
}
