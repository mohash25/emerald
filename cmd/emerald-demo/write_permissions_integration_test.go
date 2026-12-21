package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"emerald/internal/api"
	"emerald/internal/realtime"

	"github.com/redis/go-redis/v9"
)

// TestWritePermissionsOracle checks stored write rights, ownership, rollback, and committed Redis events.
func TestWritePermissionsOracle(t *testing.T) {
	first, second := os.Getenv("EMERALD_PERMISSION_DSN"), os.Getenv("EMERALD_PERMISSION_SITE_B_DSN")
	capture, redisURL := os.Getenv("EMERALD_WRITE_PERMISSION_ORACLE"), os.Getenv("EMERALD_PERMISSION_REDIS_URL")
	if first == "" || second == "" || capture == "" || redisURL == "" {
		t.Skip("set both disposable permissions DSNs, the write oracle capture and the test Redis URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		CreateDenied     int  `json:"create_denied"`
		CreateOnly       int  `json:"create_only"`
		CreateOnlyRead   int  `json:"create_only_read"`
		OwnWrite         int  `json:"own_write"`
		ForeignWrite     int  `json:"foreign_write"`
		ForeignDelete    int  `json:"foreign_delete"`
		ForeignUnchanged bool `json:"foreign_unchanged"`
		CombinedWrite    int  `json:"combined_write"`
		WriteRevoked     int  `json:"write_revoked"`
		OwnUnchanged     bool `json:"own_unchanged"`
		OwnDelete        int  `json:"own_delete"`
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	var lifecycle struct {
		Created, Updated, Deleted []string
	}
	lifecycle.Created = []string{"doc_update", "list_update"}
	lifecycle.Updated = lifecycle.Created
	lifecycle.Deleted = lifecycle.Created
	if path := os.Getenv("EMERALD_LIFECYCLE_ORACLE"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &lifecycle); err != nil {
			t.Fatal(err)
		}
	}
	const channel = "emerald:test:stored-writes"
	bridge, err := realtime.NewBridge(12345, "write-permission-fixture-shared-key", redisURL, channel)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { bridge.Close() })
	options, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	redisClient := redis.NewClient(options)
	t.Cleanup(func() { redisClient.Close() })
	subscription := redisClient.Subscribe(ctx, channel)
	t.Cleanup(func() { subscription.Close() })
	if _, err := subscription.Receive(ctx); err != nil {
		t.Fatal(err)
	}
	events := subscription.Channel()
	// Read committed Redis events in the order observed by the native oracle.
	expectEvents := func(name string, expected []string) {
		t.Helper()
		for _, want := range expected {
			select {
			case event := <-events:
				var envelope struct {
					Event   string
					Message struct{ Name string }
				}
				if event == nil {
					t.Fatal("Redis subscription closed")
				}
				if err := json.Unmarshal([]byte(event.Payload), &envelope); err != nil || envelope.Message.Name != name || envelope.Event != want {
					t.Fatalf("unexpected event for %q: %+v (%v)", name, envelope, err)
				}
			case <-ctx.Done():
				t.Fatalf("missing event for %s: %v", name, ctx.Err())
			}
		}
	}

	const admin, reader = "stored-write-admin", "stored-write-reader"
	const primaryHost, secondHost = "write-permissions.test", "write-permissions-other.test"
	const resource = "/api/resource/Write%20Permission%20Target"
	const definition = `{"doctype":"DocType","name":"Write Permission Target","fields":[{"fieldname":"title","fieldtype":"Data"}]}`
	const line = `{"doctype":"DocType","name":"Write Permission Line","istable":1,"fields":[{"fieldname":"detail","fieldtype":"Data"}]}`
	const parent = `{"doctype":"DocType","name":"Write Permission Parent","fields":[{"fieldname":"lines","fieldtype":"Table","options":"Write Permission Line"}]}`
	// Build a fresh site's permission fixtures with the supplied optional Redis bridge.
	setup := func(dsn, host string, bridge *realtime.Bridge) http.Handler {
		t.Helper()
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		router, err := buildDemo(ctx, db, host, admin, reader, bridge, []byte(definition), []byte(line), []byte(parent))
		if err != nil {
			t.Fatal(err)
		}
		return router
	}
	router := setup(first, primaryHost, bridge)
	other := setup(second, secondHost, nil)
	// Send a mutation or read through the primary site's router and check its status.
	call := func(method, path, actor, body string, want int) demoReply {
		t.Helper()
		result, status := requestDemo(t, ctx, router, method, "http://"+primaryHost+path, actor, body)
		if status != want {
			t.Fatalf("%s %s: got HTTP %d %+v, want %d", method, path, status, result, want)
		}
		return result
	}
	foreign := call(http.MethodPost, resource, admin, `{"title":"Foreign original"}`, 200)
	foreignName := foreign.Data["name"].(string)
	expectEvents(foreignName, lifecycle.Created)
	call(http.MethodPost, resource, reader, `{"title":"Denied"}`, oracle.CreateDenied)

	// Apply the selected role change as the site administrator.
	grant := func(settings string) {
		t.Helper()
		call(http.MethodPut, api.PermissionsPath, admin, settings, 200)
	}
	grant(`{"user":"purchaser@example.test","doctype":"Write Permission Target","role":"Write Base","assigned":true,"create":true}`)
	owned := call(http.MethodPost, resource, reader, `{"title":"Own original"}`, oracle.CreateOnly)
	name := owned.Data["name"].(string)
	expectEvents(name, lifecycle.Created)
	if len(owned.Data) != 2 || owned.Data["doctype"] != "Write Permission Target" {
		t.Fatalf("Create without Read exposed document values: %+v", owned)
	}
	call(http.MethodGet, resource+"/"+name, reader, "", oracle.CreateOnlyRead)

	// Older permission clients can change Read without clearing existing write flags.
	grant(`{"user":"purchaser@example.test","doctype":"Write Permission Target","role":"Write Base","assigned":true,"read":true}`)
	grant(`{"user":"purchaser@example.test","doctype":"Write Permission Target","role":"Write Owner","assigned":true,"write":{"allowed":true,"if_owner":true},"delete":{"allowed":true,"if_owner":true}}`)
	call(http.MethodPut, resource+"/"+name, reader, `{"title":"Own edited"}`, oracle.OwnWrite)
	expectEvents(name, lifecycle.Updated)
	call(http.MethodPut, resource+"/"+foreignName, reader, `{"title":"Denied"}`, oracle.ForeignWrite)
	call(http.MethodDelete, resource+"/"+foreignName, reader, "", oracle.ForeignDelete)
	unchanged := call(http.MethodGet, resource+"/"+foreignName, reader, "", 200)
	if (unchanged.Data["title"] == "Foreign original") != oracle.ForeignUnchanged || unchanged.Data["modified"] != foreign.Data["modified"] {
		t.Fatalf("denied write changed another user's record: %+v", unchanged)
	}

	grant(`{"user":"purchaser@example.test","doctype":"Write Permission Target","role":"Write Wide","assigned":true,"write":{"allowed":true}}`)
	call(http.MethodPut, resource+"/"+foreignName, reader, `{"title":"Wider grant"}`, oracle.CombinedWrite)
	expectEvents(foreignName, lifecycle.Updated)
	grant(`{"user":"purchaser@example.test","doctype":"Write Permission Target","role":"Write Wide","write":{"allowed":true}}`)
	grant(`{"user":"purchaser@example.test","doctype":"Write Permission Target","role":"Write Owner","assigned":true,"write":{"allowed":false}}`)
	call(http.MethodPut, resource+"/"+name, reader, `{"title":"Denied"}`, oracle.WriteRevoked)
	unchanged = call(http.MethodGet, resource+"/"+name, reader, "", 200)
	if (unchanged.Data["title"] == "Own edited") != oracle.OwnUnchanged {
		t.Fatalf("revoked write changed own record: %+v", unchanged)
	}
	remove := httptest.NewRequestWithContext(ctx, http.MethodDelete, "http://"+primaryHost+resource+"/"+name, nil)
	remove.Header.Set("Authorization", "Bearer "+reader)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, remove)
	if recorder.Code != oracle.OwnDelete || recorder.Body.String() != `{"data":"ok"}` {
		t.Fatalf("owner Delete returned HTTP %d %s", recorder.Code, recorder.Body.String())
	}
	expectEvents(name, lifecycle.Deleted)

	const parentPath = "/api/resource/Write%20Permission%20Parent"
	created := call(http.MethodPost, parentPath, admin, `{"lines":[{"detail":"Keep this row"}]}`, 200)
	parentName := created.Data["name"].(string)
	expectEvents(parentName, lifecycle.Created)
	call(http.MethodPut, parentPath+"/"+parentName, reader, `{"lines":[]}`, 403)
	after := call(http.MethodGet, parentPath+"/"+parentName, admin, "", 200)
	if rows := after.Data["lines"].([]any); len(rows) != 1 || rows[0].(map[string]any)["detail"] != "Keep this row" {
		t.Fatalf("denied update changed child rows: %+v", after)
	}
	_, status := requestDemo(t, ctx, other, http.MethodPost, "http://"+secondHost+resource, reader, `{"title":"Other site"}`)
	if status != oracle.CreateDenied {
		t.Fatalf("Create grant crossed sites: HTTP %d", status)
	}
	select {
	case event := <-events:
		t.Fatalf("a denied write published an event: %v", event)
	case <-time.After(150 * time.Millisecond):
	}
}
