package session

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"emerald/internal/cache"
	"github.com/redis/go-redis/v9"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestStorePersistenceIsolationAndExpiry checks worker persistence, rotation, expiry, and separation between site databases.
func TestStorePersistenceIsolationAndExpiry(t *testing.T) {
	dsn, otherDSN := os.Getenv("EMERALD_M5_SESSION_DSN"), os.Getenv("EMERALD_M5_OTHER_SESSION_DSN")
	if dsn == "" || otherDSN == "" {
		t.Skip("set EMERALD_M5_SESSION_DSN and EMERALD_M5_OTHER_SESSION_DSN to two disposable databases")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	primaryDB := openSessionDB(t, dsn)
	workerDB := openSessionDB(t, dsn)
	otherDB := openSessionDB(t, otherDSN)
	if databaseName(t, ctx, primaryDB) == databaseName(t, ctx, otherDB) {
		t.Fatal("site isolation check requires two different databases")
	}
	store, err := NewStore(ctx, primaryDB, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Start(ctx, "   ", ""); err == nil {
		t.Fatal("blank actor started a session")
	}
	worker, err := NewStore(ctx, workerDB, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	otherSite, err := NewStore(ctx, otherDB, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	first, firstGrant, err := store.Start(ctx, "reader@example.test", "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := worker.Lookup(ctx, first); err != nil || got != firstGrant {
		t.Fatalf("another worker could not read the session: %v", err)
	}
	if _, err := otherSite.Lookup(ctx, first); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another database accepted the session: %v", err)
	}
	if err := otherSite.End(ctx, first); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.Lookup(ctx, first); err != nil {
		t.Fatalf("another database revoked the session: %v", err)
	}
	var rawCookiePersisted bool
	if err := primaryDB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM "tabSessions" WHERE "sid" = $1)`, first).
		Scan(&rawCookiePersisted); err != nil || rawCookiePersisted {
		t.Fatalf("stored a reusable session identifier: %v", err)
	}

	second, secondGrant, err := worker.Start(ctx, firstGrant.Actor, first)
	if err != nil || first == second || firstGrant.CSRFToken == secondGrant.CSRFToken {
		t.Fatalf("rotation failed to generate fresh credentials: %v", err)
	}
	if _, err := store.Lookup(ctx, first); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rotated session still authenticated: %v", err)
	}
	if _, err := primaryDB.ExecContext(ctx, `UPDATE "tabSessions"
SET "expires_at" = statement_timestamp() WHERE "sid" = $1`, hashID(second)); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.Lookup(ctx, second); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired session still authenticated: %v", err)
	}

	third, _, err := store.Start(ctx, secondGrant.Actor, "")
	if err != nil {
		t.Fatal(err)
	}
	var expiredRowExists bool
	if err := workerDB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM "tabSessions" WHERE "sid" = $1)`, hashID(second)).
		Scan(&expiredRowExists); err != nil || expiredRowExists {
		t.Fatalf("starting a session did not prune an expired row: %v", err)
	}
	if err := worker.End(ctx, third); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Lookup(ctx, third); !errors.Is(err, ErrNotFound) {
		t.Fatalf("worker logout did not revoke the shared session: %v", err)
	}
}

// TestStoreRedisCacheUsesDurableVersion validates the optional cache contract using only the opt-in Redis fixture.
func TestStoreRedisCacheUsesDurableVersion(t *testing.T) {
	dsn, redisURL := os.Getenv("EMERALD_M5_SESSION_DSN"), os.Getenv("EMERALD_CACHE_TEST_REDIS_URL")
	if dsn == "" || redisURL == "" {
		t.Skip("set EMERALD_M5_SESSION_DSN and EMERALD_CACHE_TEST_REDIS_URL to disposable fixtures")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db := openSessionDB(t, dsn)
	store, err := NewStore(ctx, db, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	options, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(options)
	t.Cleanup(func() { _ = client.Close() })
	bound, err := cache.Bind(ctx, db, client)
	if err != nil {
		t.Fatal(err)
	}
	store.SetCache(bound)
	id, started, err := store.Start(ctx, "cache@example.test", "")
	if err != nil {
		t.Fatal(err)
	}
	field := hashID(id)
	key := databaseName(t, ctx, db) + "|session"
	if exists, err := client.HExists(ctx, key, field).Result(); err != nil || !exists {
		t.Fatalf("committed start did not publish cache: %v", err)
	}
	var payload cachedGrant
	value, err := client.HGet(ctx, key, field).Result()
	if err != nil || json.Unmarshal([]byte(value), &payload) != nil || payload.Actor != started.Actor || payload.CSRFToken != started.CSRFToken {
		t.Fatalf("invalid cache payload: %v", err)
	}
	got, err := store.Lookup(ctx, id)
	if err != nil || got != started {
		t.Fatalf("cached lookup differs from Start: %v", err)
	}
	if _, err := client.HDel(ctx, key, field).Result(); err != nil {
		t.Fatal(err)
	}
	got, err = store.Lookup(ctx, id)
	if err != nil || got.Actor != started.Actor || got.CSRFToken != started.CSRFToken || got.LastUpdate != started.LastUpdate || !got.Refresh {
		t.Fatalf("uncached lookup differs from Start: %v", err)
	}
	if exists, _ := client.HExists(ctx, key, field).Result(); exists {
		t.Fatal("Lookup filled Redis cache")
	}
	refilled, err := store.Refresh(ctx, id, got)
	if err != nil || refilled.LastUpdate.Equal(started.LastUpdate) {
		t.Fatalf("cache miss did not refresh session: %v", err)
	}
	if exists, _ := client.HExists(ctx, key, field).Result(); !exists {
		t.Fatal("Refresh did not repopulate Redis cache")
	}
	if _, err := db.ExecContext(ctx, `UPDATE "tabSessions" SET "sessiondata" = jsonb_set("sessiondata", '{csrf_token}', '"changed"') WHERE "sid"=$1`, field); err != nil {
		t.Fatal(err)
	}
	got, err = store.Lookup(ctx, id)
	if err != nil || got.CSRFToken != "changed" || !got.Refresh {
		t.Fatalf("lookup trusted stale cached CSRF token: %v", err)
	}
	stale := started
	stale.Refresh = true
	if _, err := store.Refresh(ctx, id, stale); err != nil {
		t.Fatalf("stale refresh should be rejected without error: %v", err)
	}
	var last time.Time
	if err := db.QueryRowContext(ctx, `SELECT "lastupdate" FROM "tabSessions" WHERE "sid"=$1`, field).Scan(&last); err != nil || !last.Equal(refilled.LastUpdate) {
		t.Fatalf("competing refresh changed session version: %v", err)
	}
}

// openSessionDB opens a disposable session database connection and registers test cleanup.
func openSessionDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("open PostgreSQL session fixture database")
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// databaseName identifies the database backing a fixture's session store.
func databaseName(t *testing.T, ctx context.Context, db *sql.DB) string {
	t.Helper()
	var name string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name); err != nil {
		t.Fatal("read PostgreSQL session fixture database identity")
	}
	return name
}
