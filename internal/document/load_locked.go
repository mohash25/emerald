package document

import (
	"context"
	"database/sql"
	"slices"

	"emerald/internal/database/postgres"
	"emerald/internal/metadata"
)

// loadLockedRecord keeps the site schema and the current record stable until
// the mutation's transaction finishes.
func loadLockedRecord(ctx context.Context, tx *sql.Tx, doctype, name string) (metadata.StoredDocType, Document, error) {
	if _, err := tx.ExecContext(ctx, "SELECT pg_catalog.pg_advisory_xact_lock_shared($1)", postgres.ModelSyncLock); err != nil {
		return metadata.StoredDocType{}, nil, err
	}
	meta, err := metadata.LoadDocType(ctx, tx, doctype)
	if err != nil {
		return metadata.StoredDocType{}, nil, err
	}
	if meta.IsChild || meta.Virtual || meta.Single || slices.ContainsFunc(meta.Fields, metadata.StoredField.IsTable) {
		return metadata.StoredDocType{}, nil, ErrUnsupportedDocType
	}
	rows, err := queryDocuments(ctx, tx, doctype, `SELECT * FROM `+meta.Table+` WHERE "name" = $1 FOR UPDATE`, name)
	if err != nil {
		return metadata.StoredDocType{}, nil, err
	}
	if len(rows) == 0 {
		return metadata.StoredDocType{}, nil, ErrNotFound
	}
	return meta, rows[0], nil
}
