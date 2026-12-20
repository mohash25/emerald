package permission

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"

	"emerald/internal/metadata"
)

// Settings controls a user's role assignment and the role's
// permissions on a regular DocType. The rule applies to all users in the role.
// Omitted write options preserve the stored grants for older clients.
type Settings struct {
	User     string     `json:"user"`
	Role     string     `json:"role"`
	DocType  string     `json:"doctype"`
	Level    int        `json:"permlevel,omitempty"`
	Assigned bool       `json:"assigned"`
	Read     bool       `json:"read"`
	Select   bool       `json:"select"`
	Create   *bool      `json:"create,omitempty"`
	Write    *WriteRule `json:"write,omitempty"`
	Delete   *WriteRule `json:"delete,omitempty"`
}

// Settings reads the permanent role assignment and effective permission rule.
func (engine *Engine) Settings(ctx context.Context, site, actor string, key Settings) (Settings, error) {
	return engine.settings(ctx, site, actor, key, false)
}

// SaveSettings changes the assignment and rule in a single site transaction.
func (engine *Engine) SaveSettings(ctx context.Context, site, actor string, key Settings) (Settings, error) {
	return engine.settings(ctx, site, actor, key, true)
}

func (engine *Engine) settings(ctx context.Context, site, actor string, key Settings, save bool) (Settings, error) {
	if !engine.CanManage(site, actor) {
		return Settings{}, ErrDenied
	}
	if !validIdentity(key.User) || !validIdentity(key.Role) || key.Role == "All" || !validIdentity(key.DocType) || key.Level < 0 || key.Level > math.MaxInt32 {
		return Settings{}, ErrInvalid
	}
	if save && key.Level > 0 && (key.Select || key.Create != nil || key.Delete != nil || (key.Write != nil && key.Write.OwnerOnly)) {
		return Settings{}, ErrInvalid
	}
	options := sql.TxOptions{ReadOnly: !save, Isolation: sql.LevelRepeatableRead}
	if save {
		options.Isolation = sql.LevelReadCommitted
	}
	tx, err := engine.db.BeginTx(ctx, &options)
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	meta, err := metadata.LoadDocType(ctx, tx, key.DocType)
	if errors.Is(err, metadata.ErrUnknownDocType) || meta.IsChild || meta.Single || meta.Virtual {
		return Settings{}, ErrInvalid
	}
	if err != nil {
		return Settings{}, err
	}
	var raw []byte
	if save {
		// Copy base permissions on first edit, as in setup_custom_perms in
		// pinned Frappe frappe/permissions.py. The row lock keeps edits to
		// different roles on the same DocType from overwriting each other.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO "tabCustom DocPerm" (doctype, rules)
			SELECT "name", COALESCE(NULLIF("source_json"::jsonb->'permissions', 'null'::jsonb), '[]'::jsonb)
			FROM "tabDocType" WHERE "name" = $1 ON CONFLICT (doctype) DO NOTHING
		`, key.DocType); err != nil {
			return Settings{}, err
		}
		err = tx.QueryRowContext(ctx, `SELECT rules FROM "tabCustom DocPerm" WHERE doctype = $1 FOR UPDATE`, key.DocType).Scan(&raw)
	} else {
		err = tx.QueryRowContext(ctx, effectiveRules, key.DocType).Scan(&raw)
	}
	if err != nil {
		return Settings{}, err
	}
	var rules []json.RawMessage
	if err := json.Unmarshal(raw, &rules); err != nil {
		return Settings{}, err
	}
	matching, err := findRoleRows(rules, key.Role, key.Level)
	if err != nil {
		return Settings{}, err
	}
	if !save {
		key = matching.settings(key)
		err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM "tabHas Role" WHERE actor = $1 AND role = $2)
		`, key.User, key.Role).Scan(&key.Assigned)
		if err != nil {
			return Settings{}, err
		}
		return key, tx.Commit()
	}
	if key.Level > 0 && (key.Read || (key.Write != nil && key.Write.Allowed)) {
		base, err := findRoleRows(rules, key.Role, 0)
		if err != nil {
			return Settings{}, err
		}
		// Frappe validates that a role has a level-zero rule before higher
		// rules can be granted. The higher rule alone never grants record access.
		if base.regularIndex < 0 && base.ownedIndex < 0 {
			return Settings{}, ErrInvalid
		}
	}
	rules, err = matching.update(rules, key)
	if err != nil {
		return Settings{}, err
	}
	raw, err = json.Marshal(rules)
	if err != nil {
		return Settings{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE "tabCustom DocPerm" SET rules = $1::jsonb WHERE doctype = $2`, string(raw), key.DocType); err != nil {
		return Settings{}, err
	}
	query := `DELETE FROM "tabHas Role" WHERE actor = $1 AND role = $2`
	if key.Assigned {
		query = `INSERT INTO "tabHas Role" (actor, role) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	}
	if _, err := tx.ExecContext(ctx, query, key.User, key.Role); err != nil {
		return Settings{}, err
	}
	matching, err = findRoleRows(rules, key.Role, key.Level)
	if err != nil {
		return Settings{}, err
	}
	return matching.settings(key), tx.Commit()
}
