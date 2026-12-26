package permission

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"emerald/internal/cache"
	"emerald/internal/core"
	"emerald/internal/document"
	"emerald/internal/metadata"

	"github.com/redis/go-redis/v9"
)

// ErrDenied identifies a rejected permission administration request.
var ErrDenied = errors.New("permission administration denied")

// ErrInvalid identifies invalid permission settings or an unsupported DocType.
var ErrInvalid = errors.New("invalid permission settings")

// Engine binds permission rules to the same database as the site's documents.
type Engine struct {
	site, administrator string
	db                  *sql.DB
	cache               *cache.RedisWrapper
	userDocuments       bool
}

// NewCachedEngine enables Redis for the same database used to check permissions.
// The caller owns the Redis connection, which may be shared by multiple sites.
func NewCachedEngine(ctx context.Context, site string, db *sql.DB, administrator string, client *redis.Client) (*Engine, error) {
	engine, err := NewEngine(site, db, administrator)
	if err != nil || client == nil {
		return engine, err
	}
	engine.cache, err = cache.Bind(ctx, db, client)
	if err != nil {
		return nil, err
	}
	return engine, nil
}

// NewEngine binds the permission evaluator to an initialized site database.
// The administrator is selected by trusted site configuration.
func NewEngine(site string, db *sql.DB, administrator string) (*Engine, error) {
	if db == nil || strings.TrimSpace(site) == "" || !validIdentity(administrator) {
		return nil, ErrInvalid
	}
	return &Engine{site: site, db: db, administrator: administrator}, nil
}

// BoundTo checks that the web router and permission engine use the same site.
func (engine *Engine) BoundTo(site string, db *sql.DB) bool {
	return engine.site == site && engine.db == db
}

// CanManage identifies the configured administrator for an authenticated site.
func (engine *Engine) CanManage(actor string) bool {
	return actor == engine.administrator
}

// EnableUserDocuments enables the User save policies after the site wires its controller.
func (engine *Engine) EnableUserDocuments() {
	engine.userDocuments = true
}

// protectedUser applies the User controller's reserved-user access rule.
func (engine *Engine) protectedUser(actor string, doc document.Document) bool {
	return engine.userDocuments && doc["doctype"] == "User" && actor != engine.administrator &&
		(doc["name"] == "Administrator" || doc["name"] == "Guest")
}

// managedUserDocument reports whether normal User authoring is configured on this site.
func (engine *Engine) managedUserDocument(doctype string) bool {
	return engine.userDocuments && doctype == "User"
}

// validIdentity rejects Guest and identity strings outside the site's supported shape.
func validIdentity(value string) bool {
	return value != "" && value != "Guest" && strings.TrimSpace(value) == value &&
		len(value) <= 140 && !strings.ContainsAny(value, "\x00\r\n\t")
}

// Read evaluates Read on the loaded record. Select alone permits queries.
func (engine *Engine) Read(ctx context.Context, tx *sql.Tx, site, actor string, doc document.Document) (document.ReadAccess, error) {
	if engine.protectedUser(actor, doc) {
		return document.ReadAccess{}, nil
	}
	doctype, _ := doc["doctype"].(string)
	grant, err := engine.resolveForSite(ctx, tx, site, actor, doctype)
	if err != nil {
		return document.ReadAccess{}, err
	}
	allowed, err := engine.hasRecordRead(ctx, tx, actor, doc, grant)
	return document.ReadAccess{Allowed: allowed, PermLevels: grant.readLevels}, err
}

// List applies Read or Select before paging and restricts Select-only projections.
func (engine *Engine) List(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (document.ListAccess, error) {
	return engine.list(ctx, tx, site, actor, doctype, "")
}

// LinkList applies User Permissions using the Link field's reference DocType.
func (engine *Engine) LinkList(ctx context.Context, tx *sql.Tx, site, actor, doctype, reference string) (document.ListAccess, error) {
	return engine.list(ctx, tx, site, actor, doctype, reference)
}

// list combines role access, linked-record restrictions, and named shares for list and Link queries.
func (engine *Engine) list(ctx context.Context, tx *sql.Tx, site, actor, doctype, reference string) (access document.ListAccess, err error) {
	if engine.managedUserDocument(doctype) && actor != engine.administrator {
		defer func() { access.ExcludedNames = []string{"Administrator", "Guest"} }()
	}
	if doctype == "DocType" || doctype == "DocField" {
		return document.ListAccess{}, document.ErrUnsupportedDocType
	}
	grant, err := engine.resolveForSite(ctx, tx, site, actor, doctype)
	if err != nil {
		return document.ListAccess{}, err
	}
	if !grant.read && !grant.selectRecord {
		// Share-only readers can query the named grants. The list and Link
		// paths apply that scope before selecting a page.
		names, err := sharedNames(ctx, tx, actor, doctype)
		return document.ListAccess{Allowed: len(names) > 0, SharedOnly: true, SharedNames: names}, err
	}
	restrictions, err := engine.restrictions(ctx, tx, actor, doctype, reference)
	if err != nil {
		return document.ListAccess{}, err
	}
	access = document.ListAccess{Allowed: true, OwnerOnly: !grant.readAll, PermLevels: grant.readLevels, Restrictions: restrictions}
	if !grant.read {
		access.OwnerOnly = !grant.selectAll
		access.SelectFields, err = metadata.LoadSelectFieldNames(ctx, tx, doctype)
		if err != nil {
			return document.ListAccess{}, err
		}
	}
	if access.OwnerOnly || len(restrictions) > 0 {
		access.SharedNames, err = sharedNames(ctx, tx, actor, doctype)
	}
	return access, err
}

// Form authorizes metadata for DocTypes the actor can open, list, or create.
func (engine *Engine) Form(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (bool, error) {
	allowed, _, err := engine.FormFieldAccess(ctx, tx, site, actor, doctype)
	return allowed, err
}

// FormFieldAccess returns the actor's write levels in the form snapshot.
func (engine *Engine) FormFieldAccess(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (bool, []int, error) {
	if core.IsPermissionDocType(doctype) && !engine.managedUserDocument(doctype) {
		return false, nil, nil
	}
	grant, err := engine.resolveForSite(ctx, tx, site, actor, doctype)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil, metadata.ErrUnknownDocType
	}
	if err != nil || grant.read || grant.selectRecord || grant.create {
		return err == nil, grant.writeLevels, err
	}
	names, err := sharedNames(ctx, tx, actor, doctype)
	return len(names) > 0, grant.writeLevels, err
}

// Create evaluates the DocType grant before a record exists.
func (engine *Engine) Create(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (document.CreateAccess, error) {
	if core.IsPermissionDocType(doctype) && !engine.managedUserDocument(doctype) {
		return document.CreateAccess{}, nil
	}
	grant, err := engine.resolveForSite(ctx, tx, site, actor, doctype)
	if err != nil || !grant.create {
		return document.CreateAccess{}, err
	}
	restrictions, err := engine.restrictions(ctx, tx, actor, doctype, "")
	return document.CreateAccess{Allowed: true, PermLevels: grant.writeLevels, DiscardRestrictedFields: true, Restrictions: restrictions}, err
}

// Update evaluates Write using the saved owner in the caller's transaction.
func (engine *Engine) Update(ctx context.Context, tx *sql.Tx, site, actor string, doc document.Document) (document.UpdateAccess, error) {
	doctype, _ := doc["doctype"].(string)
	if (core.IsPermissionDocType(doctype) && !engine.managedUserDocument(doctype)) || engine.protectedUser(actor, doc) {
		return document.UpdateAccess{}, nil
	}
	grant, err := engine.resolveForSite(ctx, tx, site, actor, doctype)
	if err != nil {
		return document.UpdateAccess{}, err
	}
	return engine.recordWriteAccess(ctx, tx, actor, doc, grant)
}

// recordWriteAccess checks role-based Write first and falls back to a share
// for the named record. Writable field levels always come from the roles.
func (engine *Engine) recordWriteAccess(ctx context.Context, tx *sql.Tx, actor string, doc document.Document, grant rights) (document.UpdateAccess, error) {
	doctype, _ := doc["doctype"].(string)
	owner, _ := doc["owner"].(string)
	access := document.UpdateAccess{PermLevels: grant.writeLevels, DiscardRestrictedNewFields: true}
	if grant.write.permits(actor, owner) {
		restrictions, err := engine.restrictions(ctx, tx, actor, doctype, "")
		if err != nil {
			return document.UpdateAccess{}, err
		}
		if restrictions.Allows(doc) {
			access.Allowed, access.Restrictions = true, restrictions
			return access, nil
		}
	}
	allowed, err := hasShare(ctx, tx, actor, doc, "write")
	access.Allowed = allowed
	return access, err
}

// Delete evaluates Delete using the saved owner in the caller's transaction.
func (engine *Engine) Delete(ctx context.Context, tx *sql.Tx, site, actor string, doc document.Document) (bool, error) {
	doctype, _ := doc["doctype"].(string)
	if core.IsPermissionDocType(doctype) {
		return false, nil
	}
	grant, err := engine.resolveForSite(ctx, tx, site, actor, doctype)
	owner, _ := doc["owner"].(string)
	if err != nil || !grant.delete.permits(actor, owner) {
		return false, err
	}
	restrictions, err := engine.restrictions(ctx, tx, actor, doctype, "")
	return restrictions.Allows(doc), err
}

// Frappe uses the complete custom rule set once any Custom DocPerm exists
// for the DocType. Before the first override, read its DocPerm children.
const effectiveRules = `
	SELECT COALESCE(
		(SELECT jsonb_agg(to_jsonb(custom) ORDER BY custom.idx, custom.name)
		 FROM "tabCustom DocPerm" custom WHERE custom.parent = dt.name),
		(SELECT jsonb_agg(to_jsonb(base) ORDER BY base.idx, base.name)
		 FROM "tabDocPerm" base WHERE base.parent = dt.name AND base.parenttype = 'DocType'
		   AND base.parentfield = 'permissions'),
		'[]'::jsonb
	)
	FROM "tabDocType" dt WHERE dt.name = $1
`

type rights struct {
	read, selectRecord, readAll, selectAll bool
	readLevels, writeLevels                []int
	create                                 bool
	write, delete, share                   recordGrant
}

// A role can grant an operation on all records or only on records the actor
// owns. Grants are additive across the actor's roles.
type recordGrant struct {
	allowed      bool
	unrestricted bool
}

// add combines another role's record grant with the existing ownership rule.
func (grant *recordGrant) add(allowed, ownerOnly bool) {
	grant.allowed = grant.allowed || allowed
	grant.unrestricted = grant.unrestricted || (allowed && !ownerOnly)
}

// permits checks whether a record grant applies to the actor given the stored owner.
func (grant recordGrant) permits(actor string, owner string) bool {
	return grant.allowed && (grant.unrestricted || strings.EqualFold(actor, owner))
}

// resolveForSite verifies the site of an operation that supplies its own transaction.
func (engine *Engine) resolveForSite(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (rights, error) {
	if site != engine.site {
		return rights{}, document.ErrPermissionDenied
	}
	return engine.resolve(ctx, tx, actor, doctype)
}

// resolve applies Frappe's role rules for records and field levels.
func (engine *Engine) resolve(ctx context.Context, tx *sql.Tx, actor, doctype string) (rights, error) {
	if !validIdentity(actor) {
		return rights{}, document.ErrPermissionDenied
	}
	cachedRoles := cachedPermissions[string](ctx, engine, rolesHash, actor)
	// A write transaction can use READ COMMITTED. Check the role revision
	// alongside effective DocPerm and fetch membership only on a cache miss.
	var raw, roleNames []byte
	var revision string
	if err := tx.QueryRowContext(ctx, `
		SELECT effective.rules, revision.roles, CASE WHEN revision.roles <> $3 AND $4 THEN COALESCE(
			(SELECT jsonb_agg(role) FROM "tabHas Role" WHERE parent = $2 AND parenttype = 'User' AND parentfield = 'roles'), '[]'::jsonb)
			END
		FROM (`+effectiveRules+`) AS effective(rules)
		CROSS JOIN (SELECT $2::text AS actor) subject
		CROSS JOIN LATERAL (`+permissionRevision+`) revision
	`, doctype, actor, cachedRoles.Revision, actor != engine.administrator).Scan(&raw, &revision, &roleNames); err != nil {
		return rights{}, fmt.Errorf("load role permissions for %q: %w", doctype, err)
	}
	result := rights{}
	admin := actor == engine.administrator
	if admin {
		result.read, result.selectRecord, result.readAll, result.selectAll, result.create = true, true, true, true, true
		result.write, result.delete, result.share = recordGrant{true, true}, recordGrant{true, true}, recordGrant{true, true}
		levels, err := administratorFieldLevels(ctx, tx, doctype)
		result.readLevels, result.writeLevels = levels, levels
		return result, err
	}
	var rules []rule
	if err := json.Unmarshal(raw, &rules); err != nil {
		return rights{}, fmt.Errorf("decode permission rules for %q: %w", doctype, err)
	}
	roles, err := permissionValues(ctx, engine, rolesHash, actor, cachedRoles, revision, roleNames)
	if err != nil {
		return rights{}, err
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
		result.share.add(rule.Share != 0, rule.OwnerOnly != 0)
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
