package auth

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	"emerald/internal/cache"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestLoginAttemptTracker exercises counter transitions against dedicated Redis fields.
func TestLoginAttemptTracker(t *testing.T) {
	dsn, redisURL := os.Getenv("EMERALD_LOGIN_LOCKOUT_DSN"), os.Getenv("EMERALD_CACHE_TEST_REDIS_URL")
	if dsn == "" || redisURL == "" {
		t.Skip("set EMERALD_LOGIN_LOCKOUT_DSN and EMERALD_CACHE_TEST_REDIS_URL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	client, err := cache.Open(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	bound, err := cache.Bind(t.Context(), db, client)
	if err != nil {
		t.Fatal(err)
	}
	key := boundKey(t, db)
	address, account := fmt.Sprintf("lockout-test-address-%d", os.Getpid()), fmt.Sprintf("lockout-test-user-%d", os.Getpid())
	fields := []string{address, account}
	t.Cleanup(func() {
		_ = client.HDel(context.Background(), key+"login_failed_count", fields...).Err()
		_ = client.HDel(context.Background(), key+"login_failed_time", fields...).Err()
	})

	tracker := NewLoginAttemptTracker(bound)
	ctx := t.Context()
	for _, limit := range []int64{0, -1, 10, 1} {
		failures := int64(4)
		if limit > 0 {
			failures = limit + 1
		}
		for n := int64(0); n < failures; n++ {
			if blocked, err := tracker.apply(ctx, address, account, true, limit); err != nil || blocked {
				t.Fatalf("limit %d failure %d blocked=%v err=%v", limit, n+1, blocked, err)
			}
		}
		for _, field := range fields {
			count, err := client.HGet(ctx, key+loginFailedCountHash, field).Int64()
			if err != nil || count != failures {
				t.Fatalf("limit %d field %s count=%d err=%v", limit, field, count, err)
			}
		}
		if limit > 0 {
			// Either field alone must block even a correct password.
			for _, pair := range [][2]string{{address, ""}, {"", account}} {
				if blocked, err := tracker.apply(ctx, pair[0], pair[1], false, limit); err != nil || !blocked {
					t.Fatalf("limit %d fields %v blocked=%v err=%v", limit, pair, blocked, err)
				}
			}
			if err := client.HSet(t.Context(), key+"login_failed_time", fields[0], "1", fields[1], "1").Err(); err != nil {
				t.Fatal(err)
			}
			blocked, err := tracker.apply(ctx, address, account, true, limit)
			if err != nil || blocked {
				t.Fatalf("expired window blocked=%v err=%v", blocked, err)
			}
		}
		if blocked, err := tracker.apply(ctx, address, account, false, limit); err != nil || blocked {
			t.Fatalf("successful reset blocked=%v err=%v", blocked, err)
		}
		for _, hash := range []string{"login_failed_count", "login_failed_time"} {
			for _, field := range fields {
				if exists, err := client.HExists(t.Context(), key+hash, field).Result(); err != nil || exists {
					t.Fatalf("%s field remained after reset: exists=%v err=%v", hash, exists, err)
				}
			}
		}
	}
}

func boundKey(t *testing.T, db *sql.DB) string {
	t.Helper()
	var database string
	if err := db.QueryRowContext(t.Context(), "SELECT current_database()").Scan(&database); err != nil {
		t.Fatal(err)
	}
	return database + "|"
}

// TestUntrackedLoginSkipsSettings needs no database when Redis tracking is absent.
func TestUntrackedLoginSkipsSettings(t *testing.T) {
	if _, err := new(LoginManager).loginAttemptLimit(t.Context()); err != nil {
		t.Fatal(err)
	}
}
