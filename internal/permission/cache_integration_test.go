package permission

import (
	"database/sql"
	"encoding/json"
	"maps"
	"os"
	"testing"

	"emerald/internal/cache"
	"emerald/internal/document"
	"emerald/internal/schema"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

// TestPermissionCacheOracle compares two fresh Emerald sites with the native cache trace.
func TestPermissionCacheOracle(t *testing.T) {
	first := os.Getenv("EMERALD_CACHE_DSN")
	second := os.Getenv("EMERALD_CACHE_SITE_B_DSN")
	url := os.Getenv("EMERALD_CACHE_TEST_REDIS_URL")
	observations := os.Getenv("EMERALD_CACHE_ORACLE")
	if first == "" || second == "" || url == "" || observations == "" {
		t.Skip("set the two disposable permission cache databases, Redis URL and oracle capture")
	}
	type observation struct {
		Records map[string]bool `json:"records"`
	}
	var oracle struct {
		Cold, Warm, Unaffected observation
		AfterPermission        observation `json:"after_permission"`
		AfterRole              observation `json:"after_role"`
		AfterRollback          observation `json:"after_rollback"`
		Race                   struct {
			DuringWrite observation `json:"during_write"`
			AfterCommit observation `json:"after_commit"`
			AfterClear  observation `json:"after_clear"`
		}
	}
	raw, err := os.ReadFile(observations)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	client, err := cache.Open(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	ctx := t.Context()
	a := seedPermissionCacheSite(t, client, first, "cache-a.test")
	b := seedPermissionCacheSite(t, client, second, "cache-b.test")
	otherProcessClient, err := cache.Open(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { otherProcessClient.Close() })
	otherProcess, err := NewCachedEngine(ctx, a.site, a.db, cacheAdmin, otherProcessClient)
	if err != nil {
		t.Fatal(err)
	}
	var database string
	if err := a.db.QueryRowContext(ctx, "SELECT current_database()").Scan(&database); err != nil {
		t.Fatal(err)
	}
	roleKey, restrictionKey := database+"|roles", database+"|user_permissions"
	assertHash := func(key string, present bool) {
		t.Helper()
		got, err := client.HExists(ctx, key, cacheActor).Result()
		if err != nil || got != present {
			t.Fatalf("hash %q exists = %v, want %v, error %v", key, got, present, err)
		}
	}

	assertHash(roleKey, false)
	assertHash(restrictionKey, false)
	checkCacheWrite(t, a, oracle.Cold.Records)
	assertHash(roleKey, true)
	assertHash(restrictionKey, true)
	checkCacheWrite(t, otherProcess, oracle.Warm.Records)
	checkCacheWrite(t, b, oracle.Unaffected.Records)

	for value, allowed := range map[string]bool{"allowed": false, "other": true} {
		if err := a.SetUserPermission(ctx, cacheAdmin, cacheRestriction(value), allowed); err != nil {
			t.Fatal(err)
		}
	}
	assertHash(roleKey, true)
	assertHash(restrictionKey, false)
	checkCacheWrite(t, a, oracle.AfterPermission.Records)
	if _, err := a.SaveSettings(ctx, cacheAdmin, cacheSettings(false)); err != nil {
		t.Fatal(err)
	}
	assertHash(roleKey, false)
	assertHash(restrictionKey, false)
	checkCacheWrite(t, a, oracle.AfterRole.Records)
	checkCacheWrite(t, b, oracle.Unaffected.Records)
	if _, err := a.SaveSettings(ctx, cacheAdmin, cacheSettings(true)); err != nil {
		t.Fatal(err)
	}
	checkCacheWrite(t, a, oracle.AfterPermission.Records)

	rollback := beginCacheRevocation(t, a)
	if err := rollback.Rollback(); err != nil {
		t.Fatal(err)
	}
	checkCacheWrite(t, a, oracle.AfterRollback.Records)

	writer := beginCacheRevocation(t, a)
	// Reproduce the oracle's ordering. Leave Redis alone after commit to
	// model a failed post-commit eviction or a late fill by an old reader.
	if err := client.Del(ctx, roleKey, restrictionKey).Err(); err != nil {
		t.Fatal(err)
	}
	checkCacheWrite(t, otherProcess, oracle.Race.DuringWrite.Records)
	assertHash(roleKey, true)
	assertHash(restrictionKey, true)
	if err := writer.Commit(); err != nil {
		t.Fatal(err)
	}
	if maps.Equal(oracle.Race.AfterCommit.Records, oracle.Race.AfterClear.Records) {
		t.Fatal("oracle fixture does not distinguish the stale grant from the committed decision")
	}
	checkCacheWrite(t, a, oracle.Race.AfterClear.Records)
	checkCachedRestriction(t, a, "allowed")
	checkCacheWrite(t, b, oracle.Unaffected.Records)

	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	checkCacheWrite(t, b, oracle.Unaffected.Records)
	checkCacheWrite(t, a, oracle.Race.AfterClear.Records)
}

// checkCachedRestriction verifies that role denial did not hide stale User Permissions.
func checkCachedRestriction(t *testing.T, engine *Engine, want string) {
	t.Helper()
	tx, err := engine.db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	rules, err := engine.userPermissionRules(t.Context(), tx, cacheActor)
	if err != nil || len(rules) != 1 || rules[0].ForValue != want {
		t.Fatalf("cached restrictions = %+v, want %q, error %v", rules, want, err)
	}
}

const cacheAdmin = "cache-administrator@example.test"
const cacheActor = "cache-actor@example.test"
const cacheDocType = "Cache Probe"

// cacheSettings sets the fixture role's Write grant and membership independently.
func cacheSettings(assigned bool) Settings {
	return Settings{User: cacheActor, Role: "Cache Probe Role", DocType: cacheDocType,
		Assigned: assigned, Read: true, Write: &WriteRule{Allowed: true}}
}

// cacheRestriction scopes the actor to the named fixture record.
func cacheRestriction(name string) UserPermission {
	return UserPermission{User: cacheActor, Allow: cacheDocType, ForValue: name}
}

// seedPermissionCacheSite installs the same actor, DocType and records on each isolated site.
func seedPermissionCacheSite(t *testing.T, client *redis.Client, dsn, site string) *Engine {
	t.Helper()
	ctx := t.Context()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	syncer, err := schema.NewSynchronizer(site, db)
	if err != nil {
		t.Fatal(err)
	}
	if err := syncer.BootstrapPermissions(ctx); err != nil {
		t.Fatal(err)
	}
	if err := syncer.SyncDocType(ctx, []byte(`{"doctype":"DocType","name":"Cache Probe","fields":[]}`)); err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO "tabUser" (name, email) VALUES ($1,$1),($2,$2)`, cacheAdmin, cacheActor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO "tabCache Probe" (name) VALUES ('allowed'),('other')`); err != nil {
		t.Fatal(err)
	}
	engine, err := NewCachedEngine(ctx, site, db, cacheAdmin, client)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.SaveSettings(ctx, cacheAdmin, cacheSettings(true)); err != nil {
		t.Fatal(err)
	}
	if err := engine.SetUserPermission(ctx, cacheAdmin, cacheRestriction("allowed"), true); err != nil {
		t.Fatal(err)
	}
	return engine
}

// checkCacheWrite exercises the normal document Write policy in a fresh request context.
func checkCacheWrite(t *testing.T, engine *Engine, want map[string]bool) {
	t.Helper()
	if len(want) != 2 {
		t.Fatalf("missing oracle decision: %v", want)
	}
	ctx := cache.WithRequestCache(t.Context())
	tx, err := engine.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for name, allowed := range want {
		access, err := engine.Update(ctx, tx, engine.site, cacheActor, document.Document{
			"doctype": cacheDocType, "name": name, "owner": cacheAdmin,
		})
		if err != nil || access.Allowed != allowed {
			t.Fatalf("%s Write %s = %v, want %v, error %v", engine.site, name, access.Allowed, allowed, err)
		}
	}
}

// beginCacheRevocation leaves the role and User Permission updates uncommitted for the concurrent reader.
func beginCacheRevocation(t *testing.T, engine *Engine) *sql.Tx {
	t.Helper()
	ctx := t.Context()
	tx, err := engine.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	if changed, err := assignRole(ctx, tx, cacheSettings(false), cacheAdmin); err != nil || !changed {
		t.Fatalf("remove fixture role: changed=%v, err=%v", changed, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE "tabUser Permission" SET for_value = 'allowed' WHERE "user" = $1`, cacheActor); err != nil {
		t.Fatal(err)
	}
	if err := revisePermissionCache(ctx, tx, cacheActor, true); err != nil {
		t.Fatal(err)
	}
	return tx
}
