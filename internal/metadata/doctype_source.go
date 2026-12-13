package metadata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func loadDocTypeSource(ctx context.Context, tx *sql.Tx, name string) ([]byte, error) {
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT "source_json" FROM "tabDocType" WHERE "name" = $1`, name).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %q", ErrUnknownDocType, name)
	}
	if err != nil {
		return nil, fmt.Errorf("load source for %q: %w", name, err)
	}
	return raw, nil
}
