package document

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
}

// UpdatePolicy checks write access against the locked, current record.
type UpdatePolicy func(ctx context.Context, tx *sql.Tx, site, actor string, doc Document) (UpdateAccess, error)

// Update saves supplied scalar fields on an existing draft. The current row
// stays locked from the write decision through the save.
func (reader *Reader) Update(ctx context.Context, site, actor, doctype, name string, policy UpdatePolicy, input map[string]json.RawMessage) (Document, error) {
	if reader == nil || policy == nil {
		return nil, ErrReaderUnavailable
	}
	if site != reader.site {
		return nil, ErrSiteMismatch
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

	// Keep metadata and table definitions stable while checking and saving.
	if _, err := tx.ExecContext(ctx, "SELECT pg_catalog.pg_advisory_xact_lock_shared($1)", postgres.ModelSyncLock); err != nil {
		return nil, err
	}
	meta, err := metadata.LoadDocType(ctx, tx, doctype)
	if err != nil {
		return nil, err
	}
	if meta.IsChild || meta.Virtual || meta.Single || slices.ContainsFunc(meta.Fields, metadata.StoredField.IsTable) {
		return nil, ErrUnsupportedDocType
	}
	rows, err := queryDocuments(ctx, tx, doctype, `SELECT * FROM `+meta.Table+` WHERE "name" = $1 FOR UPDATE`, name)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	current := rows[0]
	access, err := policy(ctx, tx, site, actor, current)
	if err != nil {
		return nil, err
	}
	if !access.Allowed {
		return nil, ErrWritePermissionDenied
	}
	if fmt.Sprint(current["docstatus"]) != "0" {
		return nil, ErrUnsupportedDocType
	}
	if err := checkModified(current["modified"], input["modified"]); err != nil {
		return nil, err
	}
	properties, err := metadata.LoadInsertProperties(ctx, tx, doctype)
	if err != nil {
		return nil, err
	}
	if properties.Autoname != "" && properties.Autoname != "hash" {
		return nil, ErrUnsupportedDocType
	}
	updated, err := saveDocumentFields(ctx, tx, meta, properties, current, access, actor, name, input)
	if err != nil {
		return nil, err
	}
	visible, err := reader.applyReadPermissions(ctx, tx, actor, updated, meta, nil)
	if errors.Is(err, ErrPermissionDenied) {
		visible = Document{"doctype": doctype, "name": name}
	} else if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return visible, nil
}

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
	if !ok || !actual.Equal(expected) {
		return ErrStaleDocument
	}
	return nil
}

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
