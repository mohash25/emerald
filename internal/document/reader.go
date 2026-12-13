package document

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"emerald/internal/metadata"
)

// Reader binds document loading and permission evaluation to one site's database.
type Reader struct {
	site   string
	db     *sql.DB
	policy ReadPolicy
}

// Document is a Frappe document with native Go values, including a doctype,
// a name and a []Document for each stored child table. Exact JSON and decimal
// numbers use json.Number. A loaded SQL NULL is represented by nil.
type Document map[string]any

// NewReader binds a trusted site database and read policy. DocTypes are
// resolved from the database at read time.
func NewReader(site string, db *sql.DB, policy ReadPolicy) (*Reader, error) {
	if strings.TrimSpace(site) == "" || db == nil || policy == nil {
		return nil, &ReadError{Site: site, Cause: ErrReaderUnavailable}
	}
	return &Reader{site: site, db: db, policy: policy}, nil
}

// GetDoc loads a complete document for trusted server code. Use Read at
// client boundaries to enforce record and field permissions.
func (reader *Reader) GetDoc(ctx context.Context, site, doctype, name string) (Document, error) {
	return reader.getDoc(ctx, site, doctype, name, "")
}

// Read loads a document, checks its record permission and filters its fields
// before returning it. The request site and actor must come from trusted context.
func (reader *Reader) Read(ctx context.Context, site, actor, doctype, name string) (Document, error) {
	if strings.TrimSpace(actor) == "" || actor == "Guest" {
		return nil, &ReadError{Site: site, Doctype: doctype, Name: name, Cause: ErrInvalidRequest}
	}
	return reader.getDoc(ctx, site, doctype, name, actor)
}

func (reader *Reader) getDoc(ctx context.Context, site, doctype, name, actor string) (Document, error) {
	doc, err := reader.readSnapshot(ctx, site, doctype, name, actor)
	if err != nil {
		return nil, &ReadError{Site: site, Doctype: doctype, Name: name, Cause: err}
	}
	return doc, nil
}

func (reader *Reader) readSnapshot(ctx context.Context, site, doctype, name, actor string) (Document, error) {
	if reader == nil || reader.db == nil || reader.site == "" || reader.policy == nil {
		return nil, ErrReaderUnavailable
	}
	if ctx == nil || strings.TrimSpace(site) == "" || strings.TrimSpace(doctype) == "" || strings.TrimSpace(name) == "" {
		return nil, ErrInvalidRequest
	}
	// The handle belongs to the site selected at construction. Verify the
	// caller’s site before starting a transaction on that handle.
	if site != reader.site {
		return nil, ErrSiteMismatch
	}
	// A single snapshot keeps metadata, document rows, and policy queries
	// consistent even if the underlying records change during the read.
	tx, err := reader.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin document read: %w", err)
	}
	defer tx.Rollback()

	meta, err := metadata.LoadDocType(ctx, tx, doctype)
	if err != nil {
		return nil, err
	}
	doc, childMeta, err := loadFromDB(ctx, tx, meta, name)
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
