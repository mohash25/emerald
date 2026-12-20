package permission

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"emerald/internal/metadata"
)

// Settings controls one user's role assignment and the role's level-zero
// permissions on a regular DocType. The rule applies to all users in the role.
type Settings struct {
	User     string `json:"user"`
	Role     string `json:"role"`
	DocType  string `json:"doctype"`
	Assigned bool   `json:"assigned"`
	Read     bool   `json:"read"`
	Select   bool   `json:"select"`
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
	if !validIdentity(key.User) || !validIdentity(key.Role) || key.Role == "All" || !validIdentity(key.DocType) {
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
		// Copy base permissions once, like Custom DocPerm. Lock the copied set
		// while updating so concurrent edits cannot silently overwrite a rule.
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
	var matching rule
	index := len(rules)
	for i, existing := range rules {
		var candidate rule
		if err := json.Unmarshal(existing, &candidate); err != nil {
			return Settings{}, err
		}
		if candidate.Role == key.Role && candidate.Level == 0 && candidate.OwnerOnly == 0 {
			matching, index = candidate, i
			break
		}
	}
	if !save {
		key.Read = matching.Read != 0
		key.Select = matching.Select != 0
		err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM "tabHas Role" WHERE actor = $1 AND role = $2)
		`, key.User, key.Role).Scan(&key.Assigned)
		if err != nil {
			return Settings{}, err
		}
		return key, tx.Commit()
	}
	keyRole, _ := json.Marshal(key.Role)
	editor := map[string]json.RawMessage{"role": keyRole}
	if index < len(rules) {
		if err := json.Unmarshal(rules[index], &editor); err != nil {
			return Settings{}, err
		}
	}
	editor["read"], editor["select"] = permissionBit(key.Read), permissionBit(key.Select)
	updated, err := json.Marshal(editor)
	if err != nil {
		return Settings{}, err
	}
	if index == len(rules) {
		rules = append(rules, updated)
	} else {
		rules[index] = updated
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
	return key, tx.Commit()
}

func permissionBit(flag bool) json.RawMessage {
	if flag {
		return json.RawMessage("1")
	}
	return json.RawMessage("0")
}
