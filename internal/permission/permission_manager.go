package permission

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"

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
	Share    *bool      `json:"share,omitempty"`
}

// Settings reads the permanent role assignment and effective permission rule.
func (engine *Engine) Settings(ctx context.Context, actor string, key Settings) (Settings, error) {
	return engine.settings(ctx, actor, key, false)
}

// SaveSettings changes the assignment and rule in a single site transaction.
func (engine *Engine) SaveSettings(ctx context.Context, actor string, key Settings) (Settings, error) {
	return engine.settings(ctx, actor, key, true)
}

// settings reads or changes the selected assignment and effective permission rule in one transaction.
func (engine *Engine) settings(ctx context.Context, actor string, key Settings, save bool) (Settings, error) {
	if !engine.CanManage(actor) {
		return Settings{}, ErrDenied
	}
	if !validIdentity(key.User) || !validIdentity(key.Role) || key.Role == "All" || !validIdentity(key.DocType) || key.Level < 0 || key.Level > math.MaxInt32 {
		return Settings{}, ErrInvalid
	}
	if save && key.Level > 0 && (key.Select || key.Create != nil || key.Delete != nil || key.Share != nil || (key.Write != nil && key.Write.OwnerOnly)) {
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
	if save {
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM "tabDocType" WHERE name = $1 FOR UPDATE`, key.DocType).Scan(&name); err != nil {
			return Settings{}, err
		}
		if err := copyDocPerm(ctx, tx, key.DocType, actor); err != nil {
			return Settings{}, err
		}
	}
	var raw []byte
	if err := tx.QueryRowContext(ctx, effectiveRules, key.DocType).Scan(&raw); err != nil {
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
			SELECT EXISTS (SELECT 1 FROM "tabHas Role" WHERE parent = $1 AND parenttype = 'User' AND parentfield = 'roles' AND role = $2)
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
	original := slices.Clone(rules)
	rules, err = matching.update(rules, key)
	if err != nil {
		return Settings{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO "tabRole" (name, role_name) VALUES ($1, $1) ON CONFLICT (name) DO NOTHING`, key.Role); err != nil {
		return Settings{}, err
	}
	rolesChanged, err := assignRole(ctx, tx, key, actor)
	if err != nil {
		return Settings{}, err
	}
	if rolesChanged {
		if err := revisePermissionCache(ctx, tx, key.User, true); err != nil {
			return Settings{}, err
		}
	}
	if err := saveCustomDocPerm(ctx, tx, key.DocType, actor, original, rules); err != nil {
		return Settings{}, err
	}
	matching, err = findRoleRows(rules, key.Role, key.Level)
	if err != nil {
		return Settings{}, err
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	if rolesChanged {
		engine.evictPermissionCache(ctx, key.User, true)
	}
	return matching.settings(key), nil
}

// WriteRule grants Write or Delete for all records or only the owner's records.
type WriteRule struct {
	Allowed   bool `json:"allowed"`
	OwnerOnly bool `json:"if_owner"`
}

// A role can have separate level-zero rows for unrestricted and owner-only
// access. Keep both rows so changing Write or Delete preserves other grants.
type rule struct {
	Role      string `json:"role"`
	Level     int    `json:"permlevel"`
	Read      int    `json:"read"`
	Select    int    `json:"select"`
	Create    int    `json:"create"`
	Write     int    `json:"write"`
	Delete    int    `json:"delete"`
	Share     int    `json:"share"`
	OwnerOnly int    `json:"if_owner"`
}

type roleRows struct {
	regular, owned           rule
	regularIndex, ownedIndex int
}

// findRoleRows locates regular and owner-only permission rows for the chosen role and level.
func findRoleRows(rows []json.RawMessage, role string, level int) (roleRows, error) {
	result := roleRows{regularIndex: -1, ownedIndex: -1}
	for i, row := range rows {
		var candidate rule
		if err := json.Unmarshal(row, &candidate); err != nil {
			return roleRows{}, err
		}
		if candidate.Role != role || candidate.Level != level {
			continue
		}
		if candidate.OwnerOnly == 0 && result.regularIndex < 0 {
			result.regular, result.regularIndex = candidate, i
		}
		if candidate.OwnerOnly != 0 && result.ownedIndex < 0 {
			result.owned, result.ownedIndex = candidate, i
		}
	}
	return result, nil
}

// settings translates regular and owner-only rows into the form's editable rule.
func (rows roleRows) settings(key Settings) Settings {
	if key.Level > 0 {
		key.Read = rows.regular.Read != 0
		key.Write = &WriteRule{Allowed: rows.regular.Write != 0}
		return key
	}
	create := rows.regular.Create != 0
	share := rows.regular.Share != 0
	key.Share = &share
	key.Read, key.Select, key.Create = rows.regular.Read != 0, rows.regular.Select != 0, &create
	key.Write = &WriteRule{Allowed: rows.regular.Write != 0 || rows.owned.Write != 0, OwnerOnly: rows.regular.Write == 0 && rows.owned.Write != 0}
	key.Delete = &WriteRule{Allowed: rows.regular.Delete != 0 || rows.owned.Delete != 0, OwnerOnly: rows.regular.Delete == 0 && rows.owned.Delete != 0}
	return key
}

// update applies the editor's supported changes to the existing regular and owner-only rows.
func (rows roleRows) update(rules []json.RawMessage, key Settings) ([]json.RawMessage, error) {
	regular := map[string]bool{"read": key.Read}
	if key.Level > 0 {
		if key.Write != nil {
			regular["write"] = key.Write.Allowed
		}
		return updateRoleRow(rules, rows.regularIndex, key.Role, key.Level, false, regular)
	}
	regular["select"] = key.Select
	if key.Share != nil {
		regular["share"] = *key.Share
	}
	owned := map[string]bool{}
	if key.Create != nil {
		regular["create"] = *key.Create
	}
	if key.Write != nil {
		regular["write"] = key.Write.Allowed && !key.Write.OwnerOnly
		owned["write"] = key.Write.Allowed && key.Write.OwnerOnly
	}
	if key.Delete != nil {
		regular["delete"] = key.Delete.Allowed && !key.Delete.OwnerOnly
		owned["delete"] = key.Delete.Allowed && key.Delete.OwnerOnly
	}
	rules, err := updateRoleRow(rules, rows.regularIndex, key.Role, 0, false, regular)
	if err != nil {
		return nil, err
	}
	if len(owned) > 0 && (rows.ownedIndex >= 0 || owned["write"] || owned["delete"]) {
		return updateRoleRow(rules, rows.ownedIndex, key.Role, 0, true, owned)
	}
	return rules, nil
}

// updateRoleRow updates supported flags while preserving unrelated data on an existing role row.
func updateRoleRow(rules []json.RawMessage, index int, role string, level int, ownerOnly bool, flags map[string]bool) ([]json.RawMessage, error) {
	key, _ := json.Marshal(role)
	row := map[string]json.RawMessage{"role": key, "if_owner": permissionBit(ownerOnly)}
	if level > 0 {
		row["permlevel"], _ = json.Marshal(level)
	}
	if index >= 0 {
		if err := json.Unmarshal(rules[index], &row); err != nil {
			return nil, err
		}
	}
	for field, allowed := range flags {
		row[field] = permissionBit(allowed)
	}
	updated, err := json.Marshal(row)
	if err != nil {
		return nil, err
	}
	if index < 0 {
		return append(rules, updated), nil
	}
	rules[index] = updated
	return rules, nil
}

// permissionBit encodes a permission flag in the numeric form used by DocPerm.
func permissionBit(flag bool) json.RawMessage {
	if flag {
		return json.RawMessage("1")
	}
	return json.RawMessage("0")
}
