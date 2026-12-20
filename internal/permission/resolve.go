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
	readLevels                             []int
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

// resolve applies level-zero role grants using the rules in the pinned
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
	}
	membership := map[string]bool{"All": true}
	for _, role := range roles {
		membership[role] = true
	}
	for _, rule := range rules {
		if !admin && !membership[rule.Role] {
			continue
		}
		if rule.Level > 0 && (rule.Read != 0 || admin) {
			result.readLevels = append(result.readLevels, rule.Level)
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
