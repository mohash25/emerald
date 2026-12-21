package session

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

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
