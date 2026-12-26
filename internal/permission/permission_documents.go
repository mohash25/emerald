package permission

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"emerald/internal/core"
)

// copyDocPerm implements the first Role Permission Manager edit on a DocType.
// The caller owns the DocType lock, which serializes creation of the override set.
func copyDocPerm(ctx context.Context, tx *sql.Tx, doctype, actor string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO "tabCustom DocPerm" (name, parent, idx, owner, modified_by, creation, modified, `+core.DocPermColumns+`)
		SELECT gen_random_uuid()::text, parent, idx, $2, $2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, `+core.DocPermColumns+`
		FROM "tabDocPerm"
		WHERE parent = $1 AND parenttype = 'DocType' AND parentfield = 'permissions'
		  AND NOT EXISTS (SELECT 1 FROM "tabCustom DocPerm" WHERE parent = $1)
	`, doctype, actor)
	return err
}

// saveCustomDocPerm updates the edited flags on individual permission
// documents. Copying and editing leave unrelated rights and rows intact.
func saveCustomDocPerm(ctx context.Context, tx *sql.Tx, doctype, actor string, before, after []json.RawMessage) error {
	for i, raw := range after {
		if i < len(before) && bytes.Equal(before[i], raw) {
			continue
		}
		var row struct {
			rule
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &row); err != nil {
			return err
		}
		if row.Name != "" {
			if _, err := tx.ExecContext(ctx, `
				UPDATE "tabCustom DocPerm"
				SET "read" = $1, "select" = $2, "create" = $3, "write" = $4, "delete" = $5, "share" = $6,
				    modified = CURRENT_TIMESTAMP, modified_by = $7
				WHERE name = $8 AND parent = $9
			`, row.Read, row.Select, row.Create, row.Write, row.Delete, row.Share, actor, row.Name, doctype); err != nil {
				return fmt.Errorf("update Custom DocPerm: %w", err)
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO "tabCustom DocPerm" (name, parent, idx, owner, modified_by, creation, modified,
			    role, permlevel, if_owner, "read", "select", "create", "write", "delete", "share")
			VALUES (gen_random_uuid()::text, $1, $2, $3, $3, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP,
			    $4, $5, $6, $7, $8, $9, $10, $11, $12)
		`, doctype, i+1, actor, row.Role, row.Level, row.OwnerOnly, row.Read, row.Select, row.Create, row.Write, row.Delete, row.Share); err != nil {
			return fmt.Errorf("insert Custom DocPerm: %w", err)
		}
	}
	return nil
}

// assignRole persists the role in the User's roles child table. The User row
// lock serializes changes from administrators editing different DocType grants.
func assignRole(ctx context.Context, tx *sql.Tx, settings Settings, actor string) (bool, error) {
	var name string
	err := tx.QueryRowContext(ctx, `SELECT name FROM "tabUser" WHERE name = $1 FOR UPDATE`, settings.User).Scan(&name)
	if err == sql.ErrNoRows {
		return false, ErrInvalid
	}
	if err != nil {
		return false, err
	}
	var rows sql.Result
	if !settings.Assigned {
		rows, err = tx.ExecContext(ctx, `
			DELETE FROM "tabHas Role" WHERE parent = $1 AND parenttype = 'User' AND parentfield = 'roles' AND role = $2
		`, name, settings.Role)
	} else {
		rows, err = tx.ExecContext(ctx, `
		INSERT INTO "tabHas Role" (name, parent, parenttype, parentfield, idx, role, owner, modified_by, creation, modified)
		SELECT gen_random_uuid()::text, $1::varchar, 'User', 'roles', COALESCE(MAX(idx), 0) + 1, $2::varchar, $3::varchar, $3::varchar, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
		FROM "tabHas Role" WHERE parent = $1 AND parenttype = 'User' AND parentfield = 'roles'
		HAVING COUNT(*) FILTER (WHERE role = $2) = 0
	`, name, settings.Role, actor)
	}
	if err != nil {
		return false, err
	}
	count, err := rows.RowsAffected()
	return count > 0, err
}
