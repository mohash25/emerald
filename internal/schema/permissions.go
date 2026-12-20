package schema

import (
	"context"
	_ "embed"
	"fmt"

	"emerald/internal/database/postgres"
)

//go:embed permissions.sql
var permissionSchema string

// BootstrapPermissions installs the permission tables for the addressed site.
// Call it during site setup before starting the permission evaluator.
func (syncer *Synchronizer) BootstrapPermissions(ctx context.Context, site string) error {
	if site != syncer.site {
		return ErrSiteMismatch
	}
	tx, err := syncer.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin permission schema setup on %q: %w", site, err)
	}
	defer tx.Rollback()

	// Serialize schema changes with DocType sync and other startup processes.
	if _, err := tx.ExecContext(ctx, "SELECT pg_catalog.pg_advisory_xact_lock($1)", postgres.ModelSyncLock); err != nil {
		return fmt.Errorf("lock site catalog on %q: %w", site, err)
	}
	if _, err := tx.ExecContext(ctx, permissionSchema); err != nil {
		return fmt.Errorf("bootstrap permission schema on %q: %w", site, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit permission schema on %q: %w", site, err)
	}
	return nil
}
