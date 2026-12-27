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

	"emerald/internal/database/postgres"
	"emerald/internal/metadata"
)

var (
	// ErrCreatePermissionDenied identifies a denied create or field write.
	ErrCreatePermissionDenied = errors.New("document create permission denied")
	// ErrMandatoryField identifies missing data for a required DocType field.
	ErrMandatoryField = errors.New("required document field is missing")
	// ErrInvalidSelect identifies a nonempty value absent from a Select field's options.
	ErrInvalidSelect = errors.New("invalid document select value")
	// ErrDuplicateName identifies an existing record with the controller's chosen name.
	ErrDuplicateName = errors.New("document name already exists")
	// ErrValidation identifies a rejected DocType lifecycle rule.
	ErrValidation = errors.New("document validation failed")
	// ErrPasswordRequirements identifies an initial User password rejected by strength policy.
	ErrPasswordRequirements = errors.New("password requirements not met")
)

// CreateAccess grants permission to create a record. Level zero is implicit.
// PermLevels grants writes to additional field permission levels.
type CreateAccess struct {
	Allowed    bool
	PermLevels []int

	// DiscardRestrictedFields uses field defaults for inaccessible input.
	DiscardRestrictedFields bool

	// Restrictions are checked against the effective new parent values.
	Restrictions RecordRestrictions
}

// CreatePolicy evaluates create access for the actor and DocType. It may query
// the operation's transaction and must leave transaction ownership intact.
type CreatePolicy func(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (CreateAccess, error)

// Creator inserts named documents on one site and filters their responses
// using the site's document reader.
type Creator struct {
	reader *Reader
	policy CreatePolicy
}

// NewCreator binds a create policy to an initialized site reader.
func NewCreator(reader *Reader, policy CreatePolicy) (*Creator, error) {
	if reader == nil || reader.db == nil || reader.policy == nil || policy == nil {
		return nil, errors.New("document creator requires a configured reader and create policy")
	}
	return &Creator{reader: reader, policy: policy}, nil
}

// Create inserts a regular, hash-named document. The actor comes from trusted
// request context. A creator without read access receives only the new identity.
func (creator *Creator) Create(ctx context.Context, actor, doctype string, input map[string]json.RawMessage) (Document, error) {
	if creator == nil || creator.reader == nil || creator.policy == nil {
		return nil, ErrReaderUnavailable
	}
	if ctx == nil || strings.TrimSpace(actor) == "" ||
		actor == "Guest" || strings.TrimSpace(doctype) == "" || input == nil {
		return nil, ErrInvalidRequest
	}

	doc, err := creator.insert(ctx, actor, doctype, input)
	if err != nil {
		return nil, fmt.Errorf("create DocType %q on %q: %w", doctype, creator.reader.site, err)
	}
	return doc, nil
}

// insert validates and saves the parent and child rows in one site transaction.
func (creator *Creator) insert(ctx context.Context, actor, doctype string, input map[string]json.RawMessage) (Document, error) {
	tx, err := creator.reader.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Keep the field rules and the target table on the same schema version.
	// Shared locks allow independent inserts on this site to proceed together.
	if _, err := tx.ExecContext(ctx, "SELECT pg_catalog.pg_advisory_xact_lock_shared($1)", postgres.ModelSyncLock); err != nil {
		return nil, fmt.Errorf("lock site catalog: %w", err)
	}
	meta, err := metadata.LoadDocType(ctx, tx, doctype)
	if err != nil {
		return nil, err
	}
	if meta.IsChild || meta.Virtual || meta.Single {
		return nil, ErrUnsupportedDocType
	}
	access, err := creator.policy(ctx, tx, creator.reader.site, actor, doctype)
	if err != nil {
		return nil, fmt.Errorf("check create permission: %w", err)
	}
	if !access.Allowed {
		return nil, ErrCreatePermissionDenied
	}
	input = maps.Clone(input)
	hooks, err := creator.reader.prepareSave(ctx, tx, doctype, nil, access.PermLevels, input)
	if err != nil {
		return nil, err
	}
	properties, err := metadata.LoadInsertProperties(ctx, tx, doctype)
	if err != nil {
		return nil, err
	}
	if hooks.Name == "" && properties.Autoname != "" && properties.Autoname != "hash" {
		return nil, fmt.Errorf("%w: naming rule %q", ErrUnsupportedDocType, properties.Autoname)
	}

	columns, values, err := buildInsertFields(meta, properties, access, input)
	if err != nil {
		return nil, err
	}
	doc, err := insertDocument(ctx, tx, meta, actor, columns, values, nil, hooks.Name)
	if err != nil {
		return nil, err
	}
	if !access.Restrictions.Allows(doc) {
		return nil, ErrCreatePermissionDenied
	}
	var children map[string]metadata.StoredDocType
	if slices.ContainsFunc(meta.Fields, metadata.StoredField.IsTable) {
		name := doc["name"].(string)
		if err := saveChildren(ctx, tx, meta, name, actor, properties.Required, access, input, true); err != nil {
			return nil, err
		}
		doc, children, err = loadFromDB(ctx, tx, meta, name, actor)
		if err != nil {
			return nil, err
		}
	}
	// Validate the complete saved graph, including tables omitted from the request.
	if err := validateLinks(ctx, tx, meta, doc, children); err != nil {
		return nil, err
	}
	if hooks.AfterSave != nil {
		if err := hooks.AfterSave(doc); err != nil {
			return nil, err
		}
	}
	visible, err := creator.reader.applyReadPermissions(ctx, tx, actor, doc, meta, children)
	if errors.Is(err, ErrPermissionDenied) {
		visible = Document{"doctype": doc["doctype"], "name": doc["name"]}
	} else if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if hooks.AfterCommit != nil {
		hooks.AfterCommit()
	}
	creator.reader.notifyUpdate(ctx, actor, doc, properties.ReadOnly)
	return visible, nil
}

// insertDocument honors a controller name or allocates a fresh hash name on collision.
func insertDocument(ctx context.Context, tx *sql.Tx, meta metadata.StoredDocType, actor string, columns []string, values []any, link *childLink, name string) (Document, error) {
	columnNames := []string{`"name"`, `"owner"`, `"modified_by"`, `"creation"`, `"modified"`}
	const utcNow = "CURRENT_TIMESTAMP AT TIME ZONE 'UTC'"
	bindings := []string{"$1", "$2", "$2", utcNow, utcNow}
	args := []any{"", actor}
	if link != nil {
		columnNames = append(columnNames, `"parent"`, `"parenttype"`, `"parentfield"`, `"idx"`)
		bindings = append(bindings, "$3", "$4", "$5", "$6")
		args = append(args, link.parent, link.parentType, link.field, link.index)
	}
	columnNames = append(columnNames, columns...)
	for _, value := range values {
		args = append(args, value)
		bindings = append(bindings, fmt.Sprintf("$%d", len(args)))
	}
	query := "INSERT INTO " + meta.Table + " (" + strings.Join(columnNames, ", ") + ") VALUES (" +
		strings.Join(bindings, ", ") + `) ON CONFLICT ("name") DO NOTHING RETURNING *`
	for range 3 {
		args[0] = name
		if name == "" {
			args[0] = NewHashName()
		}
		rows, err := queryDocuments(ctx, tx, meta.Name, query, args...)
		if err != nil {
			return nil, fmt.Errorf("insert document: %w", err)
		}
		if len(rows) == 1 {
			return rows[0], nil
		}
		if name != "" {
			return nil, ErrDuplicateName
		}
	}
	return nil, errors.New("could not allocate document name")
}
