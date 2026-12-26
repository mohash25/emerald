// Package session stores a site's browser sessions and their CSRF tokens in
// PostgreSQL so web processes share the same authentication state.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"emerald/internal/database/postgres"
)

var (
	// ErrNotFound identifies an absent, expired or revoked session.
	ErrNotFound = errors.New("browser session not found")
)

// Grant carries the actor and CSRF token for an authenticated session.
type Grant struct {
	Actor     string
	CSRFToken string
	ExpiresAt time.Time
}

// Store binds durable browser sessions to one site's database.
type Store struct {
	db       *sql.DB
	lifetime time.Duration
}

// NewStore ensures the session table exists and binds it to the site. Sessions
// have a fixed lifetime measured by the database clock.
func NewStore(ctx context.Context, db *sql.DB, lifetime time.Duration) (*Store, error) {
	if ctx == nil || db == nil || lifetime < time.Microsecond {
		return nil, errors.New("session store requires a site database and positive lifetime")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("start session bootstrap: %w", err)
	}
	defer tx.Rollback()
	// Serialize initial site setup across web processes.
	if _, err := tx.ExecContext(ctx, "SELECT pg_catalog.pg_advisory_xact_lock($1)", postgres.ModelSyncLock); err != nil {
		return nil, fmt.Errorf("lock site bootstrap: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS "tabSessions" (
	"sid" varchar(64) PRIMARY KEY,
	"user" varchar(255) NOT NULL,
	"sessiondata" jsonb NOT NULL,
	"lastupdate" timestamptz NOT NULL,
	"expires_at" timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS "tabSessions_expires_at_idx" ON "tabSessions" ("expires_at");
CREATE INDEX IF NOT EXISTS "tabSessions_user_idx" ON "tabSessions" ("user")`); err != nil {
		return nil, fmt.Errorf("bootstrap site sessions: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit session bootstrap: %w", err)
	}
	return &Store{db: db, lifetime: lifetime}, nil
}

// BoundTo verifies the auth boundary and session store use the same site database.
func (store *Store) BoundTo(db *sql.DB) bool {
	return store.db == db
}

// Start creates a fresh session after authentication. In the same
// transaction, it revokes the previous session and prunes expired rows.
func (store *Store) Start(ctx context.Context, actor, previousID string) (string, Grant, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return "", Grant{}, fmt.Errorf("start session transaction: %w", err)
	}
	defer tx.Rollback()
	id, grant, err := store.StartInTransaction(ctx, tx, actor, previousID)
	if err != nil {
		return "", Grant{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", Grant{}, fmt.Errorf("commit session: %w", err)
	}
	return id, grant, nil
}

// StartInTransaction starts a session while the authenticated User row remains locked.
func (store *Store) StartInTransaction(ctx context.Context, tx *sql.Tx, actor, previousID string) (string, Grant, error) {
	if strings.TrimSpace(actor) == "" || actor == "Guest" {
		return "", Grant{}, errors.New("session requires an authenticated actor")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM "tabSessions"
WHERE "sid" = $1 OR "expires_at" <= statement_timestamp()`, hashID(previousID)); err != nil {
		return "", Grant{}, fmt.Errorf("revoke previous and expired sessions: %w", err)
	}

	id := rand.Text()
	grant := Grant{Actor: actor, CSRFToken: rand.Text()}
	// Use the database clock so independent web processes agree on expiry.
	err := tx.QueryRowContext(ctx, `
INSERT INTO "tabSessions" ("sid", "user", "sessiondata", "lastupdate", "expires_at")
VALUES ($1, $2, jsonb_build_object('csrf_token', $3::text), statement_timestamp(),
        statement_timestamp() + $4::bigint * interval '1 microsecond')
RETURNING "expires_at"`, hashID(id), actor, grant.CSRFToken, store.lifetime.Microseconds()).Scan(&grant.ExpiresAt)
	if err != nil {
		return "", Grant{}, fmt.Errorf("insert session: %w", err)
	}
	return id, grant, nil
}

// RevokeUser removes the User's sessions in the transaction that disables the account.
func RevokeUser(ctx context.Context, tx *sql.Tx, user string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM "tabSessions" WHERE "user" = $1`, user)
	return err
}

// Lookup resolves an active session on its configured site.
func (store *Store) Lookup(ctx context.Context, id string) (Grant, error) {
	if id == "" || id == "Guest" {
		return Grant{}, ErrNotFound
	}
	var grant Grant
	err := store.db.QueryRowContext(ctx, `
SELECT "user", "sessiondata"->>'csrf_token', "expires_at"
FROM "tabSessions" WHERE "sid" = $1 AND "expires_at" > statement_timestamp()`, hashID(id)).
		Scan(&grant.Actor, &grant.CSRFToken, &grant.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Grant{}, ErrNotFound
	}
	if err != nil {
		return Grant{}, fmt.Errorf("read session: %w", err)
	}
	return grant, nil
}

// End revokes the session on its configured site.
func (store *Store) End(ctx context.Context, id string) error {
	if _, err := store.db.ExecContext(ctx, `DELETE FROM "tabSessions" WHERE "sid" = $1`, hashID(id)); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

// hashID derives the database lookup key from a browser session identifier.
func hashID(id string) string {
	// PostgreSQL keeps a digest, so stored rows cannot supply reusable cookies.
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}
