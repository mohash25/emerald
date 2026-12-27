// Package session stores a site's browser sessions and their CSRF tokens in
// PostgreSQL so web processes share the same authentication state.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"emerald/internal/cache"
	"emerald/internal/database/postgres"
)

var (
	// ErrNotFound identifies an absent, expired or revoked session.
	ErrNotFound = errors.New("browser session not found")
)

// Grant carries the actor and CSRF token for an authenticated session.
type Grant struct {
	Actor      string
	CSRFToken  string
	ExpiresAt  time.Time
	LastUpdate time.Time
	Refresh    bool
}

// Store binds durable browser sessions to one site's database.
type Store struct {
	db       *sql.DB
	lifetime time.Duration
	cache    *cache.RedisWrapper
	refresh  time.Duration
}

// NewStore ensures the session table exists and binds it to the site. Sessions
// use a sliding lifetime measured by the database clock.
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
	return &Store{db: db, lifetime: lifetime, refresh: min(lifetime/2, 600*time.Second)}, nil
}

// SetCache binds the optional site Redis namespace used to hint session resumes.
func (store *Store) SetCache(bound *cache.RedisWrapper) { store.cache = bound }

// BoundTo verifies the auth boundary and session store use the same site database.
func (store *Store) BoundTo(db *sql.DB) bool {
	return store.db == db
}

// Lifetime reports the configured sliding session lifetime.
func (store *Store) Lifetime() time.Duration { return store.lifetime }

// Start creates a fresh session after authentication. In the same
// transaction, it revokes the previous session and prunes expired rows.
func (store *Store) Start(ctx context.Context, actor, previousID string) (string, Grant, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return "", Grant{}, fmt.Errorf("start session transaction: %w", err)
	}
	defer tx.Rollback()
	id, grant, pruned, err := store.StartInTransaction(ctx, tx, actor, previousID)
	if err != nil {
		return "", Grant{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", Grant{}, fmt.Errorf("commit session: %w", err)
	}
	store.PublishStarted(ctx, id, pruned, grant)
	return id, grant, nil
}

// StartInTransaction starts a session while the authenticated User row remains locked.
func (store *Store) StartInTransaction(ctx context.Context, tx *sql.Tx, actor, previousID string) (string, Grant, []string, error) {
	if strings.TrimSpace(actor) == "" || actor == "Guest" {
		return "", Grant{}, nil, errors.New("session requires an authenticated actor")
	}
	rows, err := tx.QueryContext(ctx, `DELETE FROM "tabSessions"
WHERE "sid" = $1 OR "expires_at" <= statement_timestamp() RETURNING "sid"`, hashID(previousID))
	if err != nil {
		return "", Grant{}, nil, fmt.Errorf("revoke previous and expired sessions: %w", err)
	}
	fields, err := collectSessionFields(rows)
	if err != nil {
		return "", Grant{}, nil, err
	}

	id := rand.Text()
	grant := Grant{Actor: actor, CSRFToken: rand.Text()}
	// Use the database clock so independent web processes agree on expiry.
	err = tx.QueryRowContext(ctx, `
INSERT INTO "tabSessions" ("sid", "user", "sessiondata", "lastupdate", "expires_at")
VALUES ($1, $2, jsonb_build_object('csrf_token', $3::text), statement_timestamp(),
        statement_timestamp() + $4::bigint * interval '1 microsecond')
RETURNING "expires_at", "lastupdate"`, hashID(id), actor, grant.CSRFToken, store.lifetime.Microseconds()).
		Scan(&grant.ExpiresAt, &grant.LastUpdate)
	if err != nil {
		return "", Grant{}, nil, fmt.Errorf("insert session: %w", err)
	}
	return id, grant, fields, nil
}

// PublishStarted publishes a committed session and evicts its rotated predecessor.
func (store *Store) PublishStarted(ctx context.Context, id string, fields []string, grant Grant) {
	store.PublishRevoked(ctx, fields)
	store.cacheGrant(ctx, id, grant)
}

// RevokeUser removes a User's sessions and returns their cache fields for post-commit eviction.
func RevokeUser(ctx context.Context, tx *sql.Tx, user string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `DELETE FROM "tabSessions" WHERE "user" = $1 RETURNING "sid"`, user)
	if err != nil {
		return nil, err
	}
	return collectSessionFields(rows)
}

// collectSessionFields reads durable session identifiers returned by a DELETE.
func collectSessionFields(rows *sql.Rows) ([]string, error) {
	defer rows.Close()
	var fields []string
	for rows.Next() {
		var field string
		if err := rows.Scan(&field); err != nil {
			return nil, err
		}
		fields = append(fields, field)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return fields, nil
}

// PublishRevoked evicts the supplied durable session fields after commit.
func (store *Store) PublishRevoked(ctx context.Context, fields []string) {
	if store == nil || store.cache == nil {
		return
	}
	for _, field := range fields {
		store.cache.HDel(ctx, "session", field)
	}
}

// Lookup resolves an active session on its configured site.
func (store *Store) Lookup(ctx context.Context, id string) (Grant, error) {
	if id == "" || id == "Guest" {
		return Grant{}, ErrNotFound
	}
	var grant Grant
	field := hashID(id)
	cached := cachedGrant{}
	hasCache := false
	if store.cache != nil {
		hasCache = json.Unmarshal([]byte(store.cache.HGet(ctx, "session", field)), &cached) == nil && cached.Actor != "" && cached.CSRFToken != "" && !cached.LastUpdate.IsZero()
	}
	// PostgreSQL remains authoritative; Redis only supplies a version hint, so mismatches are misses and never replace durable values.
	var elapsed bool
	err := store.db.QueryRowContext(ctx, `
SELECT "user", "sessiondata"->>'csrf_token', "expires_at", "lastupdate",
       statement_timestamp() - "lastupdate" > $2::bigint * interval '1 microsecond'
FROM "tabSessions" WHERE "sid" = $1 AND "expires_at" > statement_timestamp()`, field, store.refresh.Microseconds()).
		Scan(&grant.Actor, &grant.CSRFToken, &grant.ExpiresAt, &grant.LastUpdate, &elapsed)
	if errors.Is(err, sql.ErrNoRows) {
		_, _ = store.db.ExecContext(ctx, `DELETE FROM "tabSessions" WHERE "sid" = $1 AND "expires_at" <= statement_timestamp()`, field)
		store.Evict(ctx, id)
		return Grant{}, ErrNotFound
	}
	if err != nil {
		return Grant{}, fmt.Errorf("read session: %w", err)
	}
	grant.Refresh = elapsed || store.cache != nil && (!hasCache || cached.Actor != grant.Actor || !cached.LastUpdate.Equal(grant.LastUpdate) || cached.CSRFToken != grant.CSRFToken)
	return grant, nil
}

// Refresh reports whether the durable session should have its sliding lifetime renewed.
func (store *Store) Refresh(ctx context.Context, id string, grant Grant) (Grant, error) {
	if !grant.Refresh || id == "" {
		return grant, nil
	}
	var updated Grant
	err := store.db.QueryRowContext(ctx, `
UPDATE "tabSessions" SET "lastupdate" = statement_timestamp(),
"expires_at" = statement_timestamp() + $3::bigint * interval '1 microsecond'
WHERE "sid" = $1 AND "user" = $2 AND "lastupdate" = $4 AND "expires_at" > statement_timestamp()
RETURNING "user", "sessiondata"->>'csrf_token', "expires_at", "lastupdate"`,
		hashID(id), grant.Actor, store.lifetime.Microseconds(), grant.LastUpdate).
		Scan(&updated.Actor, &updated.CSRFToken, &updated.ExpiresAt, &updated.LastUpdate)
	if errors.Is(err, sql.ErrNoRows) {
		return grant, nil
	}
	if err != nil {
		return Grant{}, fmt.Errorf("refresh session: %w", err)
	}
	store.cacheGrant(ctx, id, updated)
	return updated, nil
}

// End revokes the session on its configured site.
func (store *Store) End(ctx context.Context, id string) error {
	if _, err := store.db.ExecContext(ctx, `DELETE FROM "tabSessions" WHERE "sid" = $1`, hashID(id)); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	store.Evict(ctx, id)
	return nil
}

// Evict removes a session hint from the bound site's Redis cache.
func (store *Store) Evict(ctx context.Context, id string) {
	if store.cache != nil && id != "" {
		store.cache.HDel(ctx, "session", hashID(id))
	}
}

// cachedGrant stores a version hint; PostgreSQL remains authoritative for session values.
type cachedGrant struct {
	Actor      string    `json:"user"`
	CSRFToken  string    `json:"csrf_token"`
	LastUpdate time.Time `json:"last_updated"`
}

// cacheGrant records a versioned identity hint after durable session state exists.
func (store *Store) cacheGrant(ctx context.Context, id string, grant Grant) {
	if store.cache != nil && id != "" {
		data, _ := json.Marshal(cachedGrant{Actor: grant.Actor, CSRFToken: grant.CSRFToken, LastUpdate: grant.LastUpdate})
		store.cache.HSet(ctx, "session", hashID(id), string(data))
	}
}

// hashID derives the database lookup key from a browser session identifier.
func hashID(id string) string {
	// PostgreSQL keeps a digest, so stored rows cannot supply reusable cookies.
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}
