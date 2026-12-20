// Package permission resolves a site's persisted roles and DocType access rules.
// It supplies policy decisions to document operations without loading records.
package permission

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"emerald/internal/database/postgres"
	"emerald/internal/document"
	"emerald/internal/metadata"
)

// ErrDenied identifies a rejected permission administration request.
var ErrDenied = errors.New("permission administration denied")

// ErrInvalid identifies invalid permission settings or an unsupported DocType.
var ErrInvalid = errors.New("invalid permission settings")

// Engine binds permission rules to the same database as the site's documents.
type Engine struct {
	site, administrator string
	db                  *sql.DB
}

// NewEngine initializes the site-local role and custom permission stores.
// The administrator is selected by trusted site configuration.
func NewEngine(ctx context.Context, site string, db *sql.DB, administrator string) (*Engine, error) {
	if db == nil || strings.TrimSpace(site) == "" || !validIdentity(administrator) {
		return nil, ErrInvalid
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_catalog.pg_advisory_xact_lock($1)", postgres.ModelSyncLock); err != nil {
		return nil, err
	}
	// Preserve permission data in databases initialized by the earlier preview.
	if _, err := tx.ExecContext(ctx, `
		ALTER TABLE IF EXISTS emerald_role_member RENAME TO "tabHas Role";
		ALTER TABLE IF EXISTS emerald_custom_docperm RENAME TO "tabCustom DocPerm";
		CREATE TABLE IF NOT EXISTS "tabHas Role" (
			actor text NOT NULL,
			role text NOT NULL,
			PRIMARY KEY (actor, role)
		);
		CREATE TABLE IF NOT EXISTS "tabCustom DocPerm" (
			doctype text PRIMARY KEY,
			rules jsonb NOT NULL
		);
	`); err != nil {
		return nil, err
	}
	return &Engine{site: site, db: db, administrator: administrator}, tx.Commit()
}

// BoundTo checks that the web router and permission engine use the same site.
func (engine *Engine) BoundTo(site string, db *sql.DB) bool {
	return engine.site == site && engine.db == db
}

// CanManage identifies the configured administrator for an authenticated site.
func (engine *Engine) CanManage(site, actor string) bool {
	return site == engine.site && actor == engine.administrator
}

const effectiveRules = `
	SELECT COALESCE(custom.rules, source."source_json"::jsonb->'permissions', '[]'::jsonb)
	FROM "tabDocType" source LEFT JOIN "tabCustom DocPerm" custom ON custom.doctype = source."name"
	WHERE source."name" = $1
`

type rule struct {
	Role      string `json:"role"`
	Level     int    `json:"permlevel"`
	Read      int    `json:"read"`
	Select    int    `json:"select"`
	OwnerOnly int    `json:"if_owner"`
}

type rights struct {
	read, selectRecord, readAll, selectAll bool
	levels                                 []int
}

func (engine *Engine) resolve(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (rights, error) {
	if site != engine.site || !validIdentity(actor) {
		return rights{}, document.ErrPermissionDenied
	}
	var raw []byte
	if err := tx.QueryRowContext(ctx, effectiveRules, doctype).Scan(&raw); err != nil {
		return rights{}, err
	}
	var rules []rule
	if err := json.Unmarshal(raw, &rules); err != nil {
		return rights{}, err
	}
	result := rights{}
	admin := engine.CanManage(site, actor)
	if admin {
		result.read, result.selectRecord, result.readAll, result.selectAll = true, true, true, true
	}
	membership := map[string]bool{"All": true}
	if !admin {
		roles, err := tx.QueryContext(ctx, `SELECT role FROM "tabHas Role" WHERE actor = $1`, actor)
		if err != nil {
			return rights{}, err
		}
		defer roles.Close()
		for roles.Next() {
			var role string
			if err := roles.Scan(&role); err != nil {
				return rights{}, err
			}
			membership[role] = true
		}
		if err := roles.Err(); err != nil {
			return rights{}, err
		}
	}
	for _, rule := range rules {
		if !admin && !membership[rule.Role] {
			continue
		}
		if rule.Level > 0 && (rule.Read != 0 || admin) {
			result.levels = append(result.levels, rule.Level)
		}
		if rule.Level != 0 {
			continue
		}
		result.read = result.read || rule.Read != 0
		result.readAll = result.readAll || (rule.Read != 0 && rule.OwnerOnly == 0)
		result.selectRecord = result.selectRecord || rule.Select != 0
		result.selectAll = result.selectAll || (rule.Select != 0 && rule.OwnerOnly == 0)
	}
	return result, nil
}

// Read evaluates Read on the loaded record. Select alone permits queries.
func (engine *Engine) Read(ctx context.Context, tx *sql.Tx, site, actor string, doc document.Document) (document.ReadAccess, error) {
	doctype, _ := doc["doctype"].(string)
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	owner, _ := doc["owner"].(string)
	return document.ReadAccess{Allowed: grant.read && (grant.readAll || strings.EqualFold(owner, actor)), PermLevels: grant.levels}, err
}

// List applies Read or Select before paging and restricts Select-only projections.
func (engine *Engine) List(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (document.ListAccess, error) {
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	if err != nil || !grant.read && !grant.selectRecord {
		return document.ListAccess{}, err
	}
	if grant.read {
		return document.ListAccess{Allowed: true, OwnerOnly: !grant.readAll, PermLevels: grant.levels}, nil
	}
	fields, err := metadata.LoadSelectFieldNames(ctx, tx, doctype)
	return document.ListAccess{Allowed: true, OwnerOnly: !grant.selectAll, SelectFields: fields}, err
}

// Form authorizes metadata for forms the actor can open or list.
func (engine *Engine) Form(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (bool, error) {
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	if errors.Is(err, sql.ErrNoRows) {
		return false, metadata.ErrUnknownDocType
	}
	return grant.read || grant.selectRecord, err
}

func validIdentity(value string) bool {
	return value != "" && value != "Guest" && strings.TrimSpace(value) == value &&
		len(value) <= 140 && !strings.ContainsAny(value, "\x00\r\n\t")
}
