package permission

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"emerald/internal/document"
)

const effectiveRules = `
	SELECT COALESCE(custom.rules, source."source_json"::jsonb->'permissions', '[]'::jsonb)
	FROM "tabDocType" source LEFT JOIN "tabCustom DocPerm" custom ON custom.doctype = source."name"
	WHERE source."name" = $1
`

type rights struct {
	read, selectRecord, readAll, selectAll bool
	readLevels, writeLevels                []int
	create                                 bool
	write, delete                          recordGrant
}

// A role can grant an operation on all records or only on records the actor
// owns. Grants are additive across the actor's roles.
type recordGrant struct {
	allowed      bool
	unrestricted bool
}

func (grant *recordGrant) add(allowed, ownerOnly bool) {
	grant.allowed = grant.allowed || allowed
	grant.unrestricted = grant.unrestricted || (allowed && !ownerOnly)
}

func (grant recordGrant) permits(actor string, owner string) bool {
	return grant.allowed && (grant.unrestricted || strings.EqualFold(actor, owner))
}

// resolve applies record and field-level grants using the rules in the pinned
// Frappe frappe/permissions.py get_role_permissions function.
func (engine *Engine) resolve(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (rights, error) {
	if site != engine.site || !validIdentity(actor) {
		return rights{}, document.ErrPermissionDenied
	}
	// A write transaction can use READ COMMITTED. Fetch membership and the
	// effective rules in one statement so one decision sees one snapshot.
	var raw, roleNames []byte
	if err := tx.QueryRowContext(ctx, `
		SELECT effective.rules, COALESCE(
			(SELECT jsonb_agg(role) FROM "tabHas Role" WHERE actor = $2), '[]'::jsonb)
		FROM (`+effectiveRules+`) AS effective(rules)
	`, doctype, actor).Scan(&raw, &roleNames); err != nil {
		return rights{}, fmt.Errorf("load role permissions for %q: %w", doctype, err)
	}
	var rules []rule
	if err := json.Unmarshal(raw, &rules); err != nil {
		return rights{}, fmt.Errorf("decode permission rules for %q: %w", doctype, err)
	}
	var roles []string
	if err := json.Unmarshal(roleNames, &roles); err != nil {
		return rights{}, err
	}
	result := rights{}
	admin := engine.CanManage(site, actor)
	if admin {
		result.read, result.selectRecord, result.readAll, result.selectAll, result.create = true, true, true, true, true
		result.write, result.delete = recordGrant{true, true}, recordGrant{true, true}
		levels, err := administratorFieldLevels(ctx, tx, doctype)
		result.readLevels, result.writeLevels = levels, levels
		return result, err
	}
	membership := map[string]bool{"All": true}
	for _, role := range roles {
		membership[role] = true
	}
	for _, rule := range rules {
		if !membership[rule.Role] {
			continue
		}
		if rule.Level > 0 && rule.Read != 0 {
			result.readLevels = append(result.readLevels, rule.Level)
		}
		if rule.Level > 0 && rule.Write != 0 {
			result.writeLevels = append(result.writeLevels, rule.Level)
		}
		if rule.Level != 0 {
			continue
		}
		result.read = result.read || rule.Read != 0
		result.readAll = result.readAll || (rule.Read != 0 && rule.OwnerOnly == 0)
		result.selectRecord = result.selectRecord || rule.Select != 0
		result.selectAll = result.selectAll || (rule.Select != 0 && rule.OwnerOnly == 0)
		result.create = result.create || (rule.Create != 0 && rule.OwnerOnly == 0)
		result.write.add(rule.Write != 0, rule.OwnerOnly != 0)
		result.delete.add(rule.Delete != 0, rule.OwnerOnly != 0)
	}
	return result, nil
}

// The configured administrator can access levels used by the parent and its
// child fields even when a newly authored DocType has no rules for those levels.
func administratorFieldLevels(ctx context.Context, tx *sql.Tx, doctype string) ([]int, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT field.permlevel FROM "tabDocField" field
		WHERE field.parenttype = 'DocType' AND field.parentfield = 'fields' AND field.permlevel > 0
		  AND (field.parent = $1 OR field.parent IN (
			SELECT "options" FROM "tabDocField" WHERE parent = $1 AND parenttype = 'DocType'
			  AND parentfield = 'fields' AND fieldtype = 'Table'
		  ))
	`, doctype)
	if err != nil {
		return nil, fmt.Errorf("load administrator field levels: %w", err)
	}
	defer rows.Close()
	var levels []int
	for rows.Next() {
		var level int
		if err := rows.Scan(&level); err != nil {
			return nil, err
		}
		levels = append(levels, level)
	}
	return levels, rows.Err()
}
