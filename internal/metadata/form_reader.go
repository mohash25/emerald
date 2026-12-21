package metadata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrFormPermissionDenied identifies a failed Desk metadata access check.
	ErrFormPermissionDenied = errors.New("form metadata permission denied")
	// ErrInvalidFormRequest identifies missing or invalid form arguments.
	ErrInvalidFormRequest = errors.New("invalid form metadata request")
	// ErrUnsupportedForm identifies a form outside the regular DocType slice.
	ErrUnsupportedForm = errors.New("unsupported form metadata")
)

// FormPolicy authorizes the actor to load a DocType's form definition.
// Policy queries use the same read-only site transaction as metadata lookup.
type FormPolicy func(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (bool, error)

// FormFieldPolicy authorizes a form and supplies its actor's writable levels
// within the transaction used to load both parent and child metadata.
type FormFieldPolicy func(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (allowed bool, writeLevels []int, err error)

// FormReader loads Desk form definitions from its site's metadata catalog.
type FormReader struct {
	site        string
	db          *sql.DB
	policy      FormPolicy
	fieldPolicy FormFieldPolicy
}

// NewFormReader binds a metadata catalog and access policy to a site.
func NewFormReader(site string, db *sql.DB, policy FormPolicy, fieldPolicy FormFieldPolicy) (*FormReader, error) {
	if strings.TrimSpace(site) == "" || db == nil || policy == nil {
		return nil, errors.New("form metadata reader requires a site, database and policy")
	}
	return &FormReader{site: site, db: db, policy: policy, fieldPolicy: fieldPolicy}, nil
}

// ReadBundle returns the parent form and the child forms authorized by it.
func (reader *FormReader) ReadBundle(ctx context.Context, actor, doctype string) ([]FormDocType, error) {
	if !safeFormName(doctype) {
		return nil, ErrInvalidFormRequest
	}
	tx, err := reader.beginRead(ctx, actor)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var allowed bool
	var writeLevels []int
	if reader.fieldPolicy != nil {
		allowed, writeLevels, err = reader.fieldPolicy(ctx, tx, reader.site, actor, doctype)
	} else {
		allowed, err = reader.policy(ctx, tx, reader.site, actor, doctype)
	}
	if err != nil {
		return nil, fmt.Errorf("check form metadata permission: %w", err)
	}
	if !allowed {
		return nil, ErrFormPermissionDenied
	}
	source, err := loadDocTypeSource(ctx, tx, doctype)
	if err != nil {
		return nil, err
	}
	form, err := buildFormMetadata(doctype, source)
	if err != nil {
		return nil, fmt.Errorf("load form metadata for %q: %w", doctype, err)
	}
	form.WritePermLevels = writeLevels
	bundle := []FormDocType{form}
	children := map[string]FormDocType{}
	for _, field := range form.Fields {
		if field.FieldType != "Table" {
			continue
		}
		child, found := children[field.Options]
		if !found {
			childSource, err := loadDocTypeSource(ctx, tx, field.Options)
			if err != nil {
				return nil, err
			}
			child, err = decodeFormMetadata(field.Options, childSource, true)
			if err != nil {
				return nil, err
			}
			children[field.Options] = child
		}
		// Frappe includes a bundle entry per Table field even if it reuses a child.
		bundle = append(bundle, child)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return bundle, nil
}

// beginRead opens the site-bound metadata snapshot after validating the actor.
func (reader *FormReader) beginRead(ctx context.Context, actor string) (*sql.Tx, error) {
	if reader == nil || reader.db == nil || reader.policy == nil || ctx == nil {
		return nil, ErrInvalidFormRequest
	}
	if strings.TrimSpace(actor) == "" || actor == "Guest" {
		return nil, ErrFormPermissionDenied
	}
	return reader.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
}
