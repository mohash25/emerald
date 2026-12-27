package document

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Reader binds document loading and permission evaluation to one site's database.
type Reader struct {
	site        string
	db          *sql.DB
	policy      ReadPolicy
	notify      NotifyUpdate
	controllers map[string]Controller
}

// Document is a Frappe document with native Go values, including a doctype,
// a name and a []Document for each stored child table. Exact JSON and decimal
// numbers use json.Number. A loaded SQL NULL is represented by nil.
type Document map[string]any

// NewReader binds a trusted site database and read policy. DocTypes are
// resolved from the database at read time.
func NewReader(site string, db *sql.DB, policy ReadPolicy, notify NotifyUpdate, controllers ...Controller) (*Reader, error) {
	if strings.TrimSpace(site) == "" || db == nil || policy == nil {
		return nil, &ReadError{Site: site, Cause: ErrReaderUnavailable}
	}
	registry := make(map[string]Controller, len(controllers))
	for _, controller := range controllers {
		registry[controller.DocType()] = controller
	}
	return &Reader{site: site, db: db, policy: policy, notify: notify, controllers: registry}, nil
}

// GetDoc loads a complete document for trusted server code. Use Read at
// client boundaries to enforce record and field permissions.
func (reader *Reader) GetDoc(ctx context.Context, doctype, name string) (Document, error) {
	return reader.getDoc(ctx, doctype, name, "")
}

// Read loads a document, checks its record permission and filters its fields
// before returning it. The caller supplies the actor from trusted request context.
func (reader *Reader) Read(ctx context.Context, actor, doctype, name string) (Document, error) {
	if reader == nil {
		return nil, &ReadError{Doctype: doctype, Name: name, Cause: ErrReaderUnavailable}
	}
	if strings.TrimSpace(actor) == "" || actor == "Guest" {
		return nil, &ReadError{Site: reader.site, Doctype: doctype, Name: name, Cause: ErrInvalidRequest}
	}
	return reader.getDoc(ctx, doctype, name, actor)
}

// getDoc attaches site and record context to a snapshot read failure.
func (reader *Reader) getDoc(ctx context.Context, doctype, name, actor string) (Document, error) {
	if reader == nil {
		return nil, &ReadError{Doctype: doctype, Name: name, Cause: ErrReaderUnavailable}
	}
	doc, err := reader.readSnapshot(ctx, doctype, name, actor)
	if err != nil {
		return nil, &ReadError{Site: reader.site, Doctype: doctype, Name: name, Cause: err}
	}
	return doc, nil
}

// readSnapshot reads metadata, parent and child rows, and optional client permissions from one snapshot.
func (reader *Reader) readSnapshot(ctx context.Context, doctype, name, actor string) (Document, error) {
	if reader.db == nil || reader.site == "" || reader.policy == nil {
		return nil, ErrReaderUnavailable
	}
	if ctx == nil || strings.TrimSpace(doctype) == "" || strings.TrimSpace(name) == "" {
		return nil, ErrInvalidRequest
	}
	// A single snapshot keeps metadata, document rows, and policy queries
	// consistent even if the underlying records change during the read.
	tx, err := reader.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin document read: %w", err)
	}
	defer tx.Rollback()

	doc, meta, childMeta, err := loadNamedDocument(ctx, tx, doctype, name, actor)
	if err != nil {
		return nil, err
	}
	// GetDoc supplies no actor. Read validates its actor before reaching
	// this point and always follows the client permission path.
	if actor != "" {
		doc, err = reader.applyReadPermissions(ctx, tx, actor, doc, meta, childMeta)
		if err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("finish document read: %w", err)
	}
	return doc, nil
}
