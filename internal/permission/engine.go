package permission

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"emerald/internal/database/postgres"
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

func validIdentity(value string) bool {
	return value != "" && value != "Guest" && strings.TrimSpace(value) == value &&
		len(value) <= 140 && !strings.ContainsAny(value, "\x00\r\n\t")
}
