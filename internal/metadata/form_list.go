package metadata

import (
	"context"
	"fmt"
)

// List returns catalog names for regular forms the actor may open.
func (reader *FormReader) List(ctx context.Context, site, actor string) ([]string, error) {
	tx, err := reader.beginRead(ctx, site, actor)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `
SELECT "name" FROM "tabDocType"
WHERE "istable" = 0 AND "is_virtual" = 0 AND "issingle" = 0
  AND COALESCE("source_json"->>'is_submittable', '0') = '0'
ORDER BY "name"`)
	if err != nil {
		return nil, fmt.Errorf("list regular forms: %w", err)
	}
	defer rows.Close()
	var candidates []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if safeFormName(name) {
			candidates = append(candidates, name)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Finish consuming the cursor before a policy issues queries on this
	// transaction. Keep policy checks out of the catalog query.
	names := make([]string, 0, len(candidates))
	for _, name := range candidates {
		allowed, err := reader.policy(ctx, tx, site, actor, name)
		if err != nil {
			return nil, fmt.Errorf("check form metadata permission: %w", err)
		}
		if allowed {
			names = append(names, name)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return names, nil
}
