package document

import (
	"context"
	"database/sql"

	"emerald/internal/database/postgres"
	"emerald/internal/metadata"
)

// loadLockedRecord keeps the site schema and the current record stable until
// the mutation's transaction finishes.
func loadLockedRecord(ctx context.Context, tx *sql.Tx, doctype, name, actor string) (metadata.StoredDocType, Document, error) {
	if _, err := tx.ExecContext(ctx, "SELECT pg_catalog.pg_advisory_xact_lock_shared($1)", postgres.ModelSyncLock); err != nil {
		return metadata.StoredDocType{}, nil, err
	}
	meta, err := metadata.LoadDocType(ctx, tx, doctype)
	if err != nil {
		return metadata.StoredDocType{}, nil, err
	}
	if meta.IsChild || meta.Virtual {
		return metadata.StoredDocType{}, nil, ErrUnsupportedDocType
	}
	if meta.Single {
		// Single writes serialize before loading values because replacement can
		// delete and recreate every row in tabSingles.
		var locked string
		if err := tx.QueryRowContext(ctx, `SELECT "name" FROM "tabDocType" WHERE "name" = $1 FOR UPDATE`, doctype).Scan(&locked); err != nil {
			return metadata.StoredDocType{}, nil, err
		}
		doc, err := loadSingle(ctx, tx, meta, true, actor, name)
		return meta, doc, err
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
