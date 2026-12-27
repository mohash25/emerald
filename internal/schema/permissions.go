package schema

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"emerald/internal/core"
	"emerald/internal/database/postgres"
)

// BootstrapPermissions installs the built-in permission DocTypes before
// the site starts serving requests. Model and base rule changes commit together.
func (syncer *Synchronizer) BootstrapPermissions(ctx context.Context) error {
	tx, err := syncer.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin permission model sync on %q: %w", syncer.site, err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_catalog.pg_advisory_xact_lock($1)", postgres.ModelSyncLock); err != nil {
		return fmt.Errorf("lock site catalog on %q: %w", syncer.site, err)
	}
	if _, err := tx.ExecContext(ctx, createCatalog); err != nil {
		return fmt.Errorf("initialize DocType catalog: %w", err)
	}

	definitions, err := core.PermissionDocTypes()
	if err != nil {
		return err
	}
	installBaseRules := false
	var changed []string
	for _, source := range definitions {
		def, err := parseDocTypeDefinition(source, true)
		if err != nil {
			return err
		}
		var previous string
		err = tx.QueryRowContext(ctx, `SELECT source_json::text FROM "tabDocType" WHERE name = $1`, def.name).Scan(&previous)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		exists := err == nil
		if def.name == "DocPerm" {
			installBaseRules = !exists
		}
		// DocType is the catalog itself. Its storage must precede model sync.
		if def.name != "DocType" && !def.single {
			if err := syncTable(ctx, tx, def, exists); err != nil {
				return fmt.Errorf("synchronize built-in %q: %w", def.name, err)
			}
		}
		if previous != def.source {
			changed = append(changed, def.name)
			if err := storeDefinition(ctx, tx, def); err != nil {
				return fmt.Errorf("register built-in %q: %w", def.name, err)
			}
		}
		if def.single {
			if err := initializeSingle(ctx, tx, def); err != nil {
				return fmt.Errorf("initialize built-in Single %q: %w", def.name, err)
			}
		}
	}
	if installBaseRules {
		if err := syncBasePermissions(ctx, tx, ""); err != nil {
			return err
		}
	} else {
		for _, name := range changed {
			if err := syncBasePermissions(ctx, tx, name); err != nil {
				return err
			}
		}
	}
	// These are the two indexes installed by DocShare.on_doctype_update.
	if _, err := tx.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS docshare_user_doctype ON "tabDocShare" ("user", share_doctype);
		CREATE INDEX IF NOT EXISTS docshare_doctype_name ON "tabDocShare" (share_doctype, share_name)
	`); err != nil {
		return fmt.Errorf("index DocShare: %w", err)
	}
	// These internal revisions version cache inputs independently of DocType rows.
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS emerald_permission_cache_revision (
		    actor text PRIMARY KEY,
		    roles uuid NOT NULL DEFAULT gen_random_uuid(),
		    user_permissions uuid NOT NULL DEFAULT gen_random_uuid()
		);
		INSERT INTO emerald_permission_cache_revision (actor) VALUES ('')
		ON CONFLICT (actor) DO NOTHING
	`); err != nil {
		return fmt.Errorf("initialize permission cache revisions: %w", err)
	}
	// Frappe's installer creates __Auth separately from the DocType tables.
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS "__Auth" (
			doctype varchar(140) NOT NULL,
			name varchar(255) NOT NULL,
			fieldname varchar(140) NOT NULL,
			password text NOT NULL,
			encrypted integer NOT NULL DEFAULT 0,
			PRIMARY KEY (doctype, name, fieldname)
		)
	`); err != nil {
		return fmt.Errorf("initialize site credentials: %w", err)
	}
	return tx.Commit()
}

// syncBasePermissions materializes the DocPerm children from definition JSON.
// A blank name is used only when installing the permission DocTypes on a site.
func syncBasePermissions(ctx context.Context, tx *sql.Tx, name string) error {
	var installed bool
	if err := tx.QueryRowContext(ctx, `SELECT to_regclass('"tabDocPerm"') IS NOT NULL`).Scan(&installed); err != nil || !installed {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM "tabDocPerm" WHERE parenttype = 'DocType' AND parentfield = 'permissions'
		  AND ($1 = '' OR parent = $1)
	`, name); err != nil {
		return fmt.Errorf("replace base DocPerm rows: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO "tabDocPerm" (name, parent, parenttype, parentfield, idx, `+core.DocPermColumns+`)
		SELECT gen_random_uuid()::text, dt.name, 'DocType', 'permissions', permission.position, `+permissionValues+`
		FROM "tabDocType" dt
		CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(dt.source_json::jsonb->'permissions','null'::jsonb),'[]'::jsonb))
		  WITH ORDINALITY AS permission(value, position)
		CROSS JOIN LATERAL jsonb_populate_record(NULL::"tabDocPerm", permission.value) AS perm
		WHERE ($1 = '' OR dt.name = $1) AND COALESCE(perm."role", '') <> ''
	`, name); err != nil {
		return fmt.Errorf("install base DocPerm rows: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO "tabRole" (name, role_name)
		SELECT DISTINCT role, role FROM "tabDocPerm" WHERE ($1 = '' OR parent = $1)
		ON CONFLICT (name) DO NOTHING
	`, name); err != nil {
		return fmt.Errorf("register roles referenced by DocType definitions: %w", err)
	}
	return nil
}

const permissionValues = `perm."role", COALESCE(perm."permlevel", 0), COALESCE(perm."if_owner", 0),
	COALESCE(perm."read", 0), COALESCE(perm."write", 0), COALESCE(perm."create", 0), COALESCE(perm."delete", 0),
	COALESCE(perm."submit", 0), COALESCE(perm."cancel", 0), COALESCE(perm."amend", 0), COALESCE(perm."report", 0),
	COALESCE(perm."export", 0), COALESCE(perm."import", 0), COALESCE(perm."share", 0), COALESCE(perm."print", 0),
	COALESCE(perm."email", 0), COALESCE(perm."select", 0), COALESCE(perm."mask", 0)`
