package schema

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"emerald/internal/database/postgres"
	"emerald/internal/metadata"
)

var (
	// ErrUnsupportedSchema reports a definition or schema change outside additive sync.
	ErrUnsupportedSchema = errors.New("unsupported DocType schema")
	// ErrInvalidTableTarget reports a Table field pointing to an incompatible DocType.
	ErrInvalidTableTarget = errors.New("Table field requires a child DocType")
	// ErrInvalidLinkTarget reports a Link definition pointing to an unsupported DocType.
	ErrInvalidLinkTarget = errors.New("Link field requires a regular DocType")
)

// Synchronizer binds schema maintenance to one trusted site database.
type Synchronizer struct {
	site string
	db   *sql.DB
}

// NewSynchronizer binds a site name to its database handle. The caller owns
// the database and authenticates the operator before invoking schema sync.
func NewSynchronizer(site string, db *sql.DB) (*Synchronizer, error) {
	if strings.TrimSpace(site) == "" || db == nil {
		return nil, errors.New("schema synchronizer requires a site and database")
	}
	return &Synchronizer{site: site, db: db}, nil
}

// SyncDocType imports one regular or Single DocType JSON definition and
// synchronizes its storage. Existing data and columns are preserved. Catalog
// and DDL changes become visible in a single commit.
func (syncer *Synchronizer) SyncDocType(ctx context.Context, data []byte) error {
	if syncer == nil || syncer.db == nil || ctx == nil {
		return errors.New("schema sync requires a configured synchronizer and context")
	}
	def, err := parseDefinition(data)
	if err != nil {
		return fmt.Errorf("parse definition on %q: %w", syncer.site, err)
	}
	if err := syncer.sync(ctx, def, nil); err != nil {
		return fmt.Errorf("sync DocType %q on %q: %w", def.name, syncer.site, err)
	}
	return nil
}

// sync updates table storage and the registered definition together.
// Interactive authoring supplies authorizeCreate to require a new entry and
// check the actor within the same transaction as the schema changes.
func (syncer *Synchronizer) sync(ctx context.Context, def definition, authorizeCreate func(*sql.Tx) error) error {
	tx, err := syncer.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Bootstrap and table inspection must see the preceding sync's commit.
	// PostgreSQL advisory locks are scoped to the current site database.
	if _, err := tx.ExecContext(ctx, "SELECT pg_catalog.pg_advisory_xact_lock($1)", postgres.ModelSyncLock); err != nil {
		return fmt.Errorf("lock site catalog: %w", err)
	}
	if authorizeCreate != nil {
		if err := authorizeCreate(tx); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, createCatalog); err != nil {
		return fmt.Errorf("bootstrap DocType catalog: %w", err)
	}

	var previous string
	var previousChild, previousSingle bool
	err = tx.QueryRowContext(ctx, `SELECT "source_json"::text, COALESCE("istable", 0) <> 0, COALESCE("issingle", 0) <> 0 FROM "tabDocType" WHERE "name" = $1`, def.name).Scan(&previous, &previousChild, &previousSingle)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read registered definition: %w", err)
	}
	if err == nil && authorizeCreate != nil {
		return ErrDocTypeExists
	}
	exists := err == nil
	if exists && (previousChild != def.child || previousSingle != def.single) {
		return ErrUnsupportedSchema
	}
	// Resolve regular Link and Table targets in this site's catalog before
	// creating or changing storage. Singles store scalar text rows and do not
	// own related tables, so their links do not require local target tables.
	if !def.single {
		for _, field := range def.fields {
			if field.Type == "Link" && !def.child && field.Options == def.name {
				continue
			}
			if !field.IsTable() && field.Type != "Link" {
				continue
			}
			target, err := metadata.LoadDocType(ctx, tx, field.Options)
			if err != nil {
				return err
			}
			if field.Type == "Link" {
				if target.IsChild || target.Single || target.Virtual {
					return fmt.Errorf("%w: %w for field %q", ErrUnsupportedSchema, ErrInvalidLinkTarget, field.Name)
				}
				continue
			}
			if !target.IsChild || target.Single || target.Virtual {
				return fmt.Errorf("%w: %w for field %q", ErrUnsupportedSchema, ErrInvalidTableTarget, field.Name)
			}
		}
	}
	if !def.single {
		if err := syncTable(ctx, tx, def, exists); err != nil {
			return fmt.Errorf("synchronize table: %w", err)
		}
	}
	if previous != def.source {
		if err := storeDefinition(ctx, tx, def); err != nil {
			return fmt.Errorf("register definition: %w", err)
		}
		if err := syncBasePermissions(ctx, tx, def.name); err != nil {
			return err
		}
	}
	if def.single {
		if err := initializeSingle(ctx, tx, def); err != nil {
			return fmt.Errorf("initialize Single: %w", err)
		}
	}
	return tx.Commit()
}
