package schema

import (
	"context"
	"database/sql"
)

// ListChildTypes returns same-site table targets to actors who can author DocTypes.
func (author *DocTypeAuthor) ListChildTypes(ctx context.Context, site, actor string) ([]string, error) {
	if site != author.syncer.site {
		return nil, ErrSiteMismatch
	}
	tx, err := author.syncer.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := author.checkPermission(ctx, tx, site, actor); err != nil {
		return nil, err
	}

	// A newly configured site can enter the editor before its first schema sync.
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT to_regclass('"tabDocType"') IS NOT NULL`).Scan(&exists); err != nil {
		return nil, err
	}
	names := []string{}
	if !exists {
		return names, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT "name" FROM "tabDocType" WHERE "istable" = 1 AND "issingle" = 0 AND "is_virtual" = 0 ORDER BY "name"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return names, tx.Commit()
}
