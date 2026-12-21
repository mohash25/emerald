package permission

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"emerald/internal/document"
	"emerald/internal/metadata"
)

// UserPermission limits an actor to a named record of the Allow DocType.
// ApplicableFor limits where the rule applies. Empty means all DocTypes.
type UserPermission struct {
	User          string `json:"user"`
	Allow         string `json:"allow"`
	ForValue      string `json:"for_value"`
	ApplicableFor string `json:"applicable_for"`
}

// restrictions resolves the applicable User Permission rules for a DocType and its query context.
func (engine *Engine) restrictions(ctx context.Context, tx *sql.Tx, actor, doctype, reference string) (document.RecordRestrictions, error) {
	if actor == engine.administrator {
		return nil, nil
	}

	// Frappe uses reference_doctype for a search target's name and the
	// queried DocType for its own Link fields (DatabaseQuery.add_user_permissions).
	if reference == "" {
		reference = doctype
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT "allow", for_value, COALESCE(applicable_for, '') FROM "tabUser Permission"
		WHERE "user" = $1 AND (apply_to_all_doctypes = 1 OR applicable_for IN ($2, $3))
		ORDER BY "allow", applicable_for, for_value
	`, actor, doctype, reference)
	if err != nil {
		return nil, fmt.Errorf("load User Permissions for %q: %w", doctype, err)
	}
	defer rows.Close()
	var allowedNames []string
	allowedLinks := map[string][]string{}
	for rows.Next() {
		var allow, value, applies string
		if err := rows.Scan(&allow, &value, &applies); err != nil {
			return nil, err
		}
		if allow == doctype && (applies == "" || applies == reference) {
			allowedNames = append(allowedNames, value)
		}
		if applies == "" || applies == doctype {
			allowedLinks[allow] = append(allowedLinks[allow], value)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var restrictions document.RecordRestrictions
	if len(allowedNames) > 0 {
		restrictions = append(restrictions, document.FieldRestriction{Field: "name", Values: allowedNames})
	}
	if len(allowedLinks) == 0 {
		return restrictions, nil
	}
	meta, err := metadata.LoadDocType(ctx, tx, doctype)
	if err != nil {
		return nil, err
	}
	ignored, err := metadata.UserPermissionExemptFields(ctx, tx, doctype)
	if err != nil {
		return nil, err
	}
	for _, field := range meta.Fields {
		values := allowedLinks[field.Options]
		if field.Type == "Link" && !field.Virtual && !ignored[field.Name] && len(values) > 0 {
			// The oracle's default (non-strict) setting permits empty optional Links.
			restrictions = append(restrictions, document.FieldRestriction{Field: field.Name, Values: values, AllowEmpty: true})
		}
	}
	return restrictions, nil
}

// UserPermissions lists a user's configured rules for the site administrator.
func (engine *Engine) UserPermissions(ctx context.Context, actor, user string) ([]UserPermission, error) {
	if !engine.CanManage(actor) {
		return nil, ErrDenied
	}
	if !validIdentity(user) {
		return nil, ErrInvalid
	}
	rows, err := engine.db.QueryContext(ctx, `
		SELECT "allow", for_value, COALESCE(applicable_for, '') FROM "tabUser Permission"
		WHERE "user" = $1 ORDER BY "allow", applicable_for, for_value
	`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []UserPermission{}
	for rows.Next() {
		rule := UserPermission{User: user}
		if err := rows.Scan(&rule.Allow, &rule.ForValue, &rule.ApplicableFor); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

// SetUserPermission adds or removes an exact rule on the addressed site.
func (engine *Engine) SetUserPermission(ctx context.Context, actor string, rule UserPermission, allowed bool) error {
	if !engine.CanManage(actor) {
		return ErrDenied
	}
	if !validIdentity(rule.User) || !validIdentity(rule.Allow) || !validIdentity(rule.ForValue) ||
		(rule.ApplicableFor != "" && !validIdentity(rule.ApplicableFor)) {
		return ErrInvalid
	}

	tx, err := engine.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if allowed {
		// Keep the target available until the User Permission is committed.
		// Acquire this before the User lock, as DocType administration does.
		meta, err := regularDocType(ctx, tx, rule.Allow)
		if err != nil {
			return err
		}
		if rule.ApplicableFor != "" && rule.ApplicableFor != rule.Allow {
			if _, err := regularDocType(ctx, tx, rule.ApplicableFor); err != nil {
				return err
			}
		}
		var target string
		err = tx.QueryRowContext(ctx, `SELECT "name" FROM `+meta.Table+` WHERE "name" = $1 FOR KEY SHARE`, rule.ForValue).Scan(&target)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
	}
	// Manage named User Permission records in the same transaction as the
	// validation. Lock the User so concurrent requests cannot add duplicates.
	var user string
	if err := tx.QueryRowContext(ctx, `SELECT name FROM "tabUser" WHERE name = $1 FOR UPDATE`, rule.User).Scan(&user); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalid
		}
		return err
	}
	var savedName string
	err = tx.QueryRowContext(ctx, `
		SELECT name FROM "tabUser Permission"
		WHERE "user" = $1 AND "allow" = $2 AND for_value = $3 AND COALESCE(applicable_for, '') = $4
	`, rule.User, rule.Allow, rule.ForValue, rule.ApplicableFor).Scan(&savedName)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !allowed {
		if savedName != "" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM "tabUser Permission" WHERE name = $1`, savedName); err != nil {
				return err
			}
		}
		return tx.Commit()
	}
	if savedName != "" {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO "tabUser Permission" (name, owner, modified_by, creation, modified, "user", "allow",
		    for_value, applicable_for, apply_to_all_doctypes)
		VALUES (gen_random_uuid()::text, $5, $5, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, $1, $2,
		    $3, NULLIF($4, ''), ($4 = '')::integer)
	`, rule.User, rule.Allow, rule.ForValue, rule.ApplicableFor, actor); err != nil {
		return err
	}
	return tx.Commit()
}

// regularDocType resolves a stored parent DocType that can be targeted by a User Permission.
func regularDocType(ctx context.Context, tx *sql.Tx, name string) (metadata.StoredDocType, error) {
	meta, err := metadata.LoadDocType(ctx, tx, name)
	if errors.Is(err, metadata.ErrUnknownDocType) || meta.IsChild || meta.Single || meta.Virtual {
		return metadata.StoredDocType{}, ErrInvalid
	}
	return meta, err
}
