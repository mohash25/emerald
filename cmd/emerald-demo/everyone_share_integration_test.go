package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"emerald/internal/api"
	"emerald/internal/permission"
	"emerald/internal/realtime"
	"emerald/internal/schema"
	"emerald/internal/web"
)

// TestEveryoneShareOracle replays the Frappe Everyone grant and revocation
// outcomes through Emerald's HTTP handlers on two site databases.
func TestEveryoneShareOracle(t *testing.T) {
	first, second, capture := os.Getenv("EMERALD_DOCSHARE_DSN"), os.Getenv("EMERALD_DOCSHARE_SITE_B_DSN"), os.Getenv("EMERALD_EVERYONE_SHARE_ORACLE")
	if first == "" || second == "" || capture == "" {
		t.Skip("set both disposable DocShare DSNs and the Everyone share oracle capture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	type access struct {
		Read  *bool `json:"read_with_field_filter"`
		List  *bool `json:"list_is_shared_only"`
		Link  *bool `json:"link_is_shared_only"`
		Other bool  `json:"other_read"`
		Write bool
	}
	type shareRights struct {
		Everyone int
		User     *string
		Read     int
		Write    int
	}
	var native struct {
		Before, Alice, Bob, Guest access
		Grant                     shareRights
		SameRow                   bool         `json:"same_row"`
		WriteGrant                shareRights  `json:"write_grant"`
		WriteRecipient            access       `json:"write_recipient"`
		WriteRevoke               shareRights  `json:"write_revoke"`
		AfterWriteRevoke          access       `json:"after_write_revoke"`
		ReadRevoke                *shareRights `json:"read_revoke"`
		AfterRevokeAlice          access       `json:"after_revoke_alice"`
		AfterRevokeBob            access       `json:"after_revoke_bob"`
		Saved                     struct {
			Title                   string
			ProtectedValuePreserved bool `json:"protected_value_preserved"`
		}
	}
	if err := json.Unmarshal(raw, &native); err != nil {
		t.Fatal(err)
	}
	const alice, bob, grantor = "alice@example.test", "bob@example.test", "grantor@example.test"
	const doctype, source = "Shared Draft", "Share Reference"
	const visible, hidden = "draft-b", "draft-a"
	const siteA, siteB = "everyone.test", "everyone-other.test"
	const key = "emerald-everyone-test-realtime-key"
	var bridge *realtime.Bridge
	if redis := os.Getenv("EMERALD_PERMISSION_REDIS_URL"); redis != "" {
		bridge, err = realtime.NewBridge(12345, key, redis, "emerald:test:everyone")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { bridge.Close() })
	}
	sites := make(map[string]web.Site)
	for host, dsn := range map[string]string{siteA: first, siteB: second} {
		// Both sites have identical user and document names so the second site
		// would expose any grant applied across the site boundary.
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		syncer, err := schema.NewSynchronizer(host, db)
		if err != nil {
			t.Fatal(err)
		}
		if err := syncer.BootstrapPermissions(ctx); err != nil {
			t.Fatal(err)
		}
		for _, data := range []string{
			`{"doctype":"DocType","name":"Shared Draft","title_field":"title","show_title_field_in_link":1,"fields":[{"fieldname":"title","fieldtype":"Data"},{"fieldname":"private_note","fieldtype":"Data","permlevel":1}]}`,
			`{"doctype":"DocType","name":"Share Reference","fields":[{"fieldname":"draft","fieldtype":"Link","options":"Shared Draft"}]}`,
		} {
			if err := syncer.SyncDocType(ctx, []byte(data)); err != nil {
				t.Fatal(err)
			}
		}
		for _, user := range []string{demoActor, alice, bob, grantor} {
			if _, err := db.ExecContext(ctx, `INSERT INTO "tabUser" (name,email) VALUES ($1,$1)`, user); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO "tabShared Draft" (name,title,private_note,owner)
			VALUES ($1,'Private draft','Private',$3),($2,'Shared draft','Private',$3)
		`, hidden, visible, demoActor); err != nil {
			t.Fatal(err)
		}
		engine, err := permission.NewEngine(host, db, demoActor)
		if err != nil {
			t.Fatal(err)
		}
		sites[host] = web.Site{Database: db, Permissions: engine, Realtime: bridge}
	}
	handler, err := web.NewServer(sites, func(r *http.Request, _ string) (string, error) {
		switch actor := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); actor {
		case demoActor, alice, bob, grantor:
			return actor, nil
		default:
			return "", api.ErrUnauthenticated
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the same HTTP routes and authentication boundary as Desk.
	request := func(host, method, path, actor, payload string, code int, dest any) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, method, "http://"+host+path, strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+actor)
		req.Header.Set("X-Emerald-Realtime-Key", key)
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("%s %s as %s on %s got HTTP %d, want %d: %s", method, path, actor, host, w.Code, code, w.Body)
		}
		if dest != nil {
			if err := json.Unmarshal(w.Body.Bytes(), dest); err != nil {
				t.Fatal(err)
			}
		}
		return w
	}
	const resource = "/api/resource/Shared%20Draft"
	query := "?" + url.Values{"doctype": {doctype}, "name": {visible}}.Encode()
	// Compare named reads, lists and Link lookup under the same grant.
	check := func(host, actor string, want access, title string) {
		t.Helper()
		// Map the oracle's access decisions to the HTTP status for a user or Guest.
		expect := func(allowed *bool) int {
			if allowed != nil && *allowed {
				return 200
			}
			if actor == "Guest" {
				return 401
			}
			return 403
		}
		var row struct{ Data map[string]any }
		request(host, http.MethodGet, resource+"/"+visible, actor, "", expect(want.Read), &row)
		if want.Read != nil && (row.Data["title"] != title || row.Data["private_note"] != nil) {
			t.Fatalf("named read differs from Frappe: %v", row.Data)
		}
		request(host, http.MethodGet, resource+"/"+hidden, actor, "", expect(&want.Other), nil)
		var list struct{ Data []struct{ Name string } }
		// The hidden record sorts first. The query must filter it before
		// applying the one-record page limit.
		page := "?order_by=name+asc&limit=1"
		request(host, http.MethodGet, resource+page, actor, "", expect(want.List), &list)
		if want.List != nil && (len(list.Data) != 1 || list.Data[0].Name != visible) {
			t.Fatalf("list did not apply share before pagination: %+v", list.Data)
		}
		link := "?" + url.Values{"doctype": {doctype}, "reference_doctype": {source}, "link_fieldname": {"draft"}}.Encode()
		var choices struct{ Message []struct{ Value string } }
		request(host, http.MethodGet, api.LinkSearchPath+link, actor, "", expect(want.Link), &choices)
		if want.Link != nil && (len(choices.Message) != 1 || choices.Message[0].Value != visible) {
			t.Fatalf("Link lookup differs from Frappe: %+v", choices.Message)
		}
	}
	// Compare the stored rights and return the Everyone row name to check reuse.
	set := func(right string, value int, expected *shareRights) string {
		t.Helper()
		body, err := json.Marshal(map[string]any{"doctype": doctype, "name": visible, "everyone": 1, "permission_to": right, "value": value})
		if err != nil {
			t.Fatal(err)
		}
		var reply struct{ Message *permission.DocShare }
		request(siteA, http.MethodPost, api.ShareSetPermissionPath, demoActor, string(body), 200, &reply)
		if expected == nil && reply.Message == nil {
			return ""
		}
		if reply.Message == nil || expected == nil {
			t.Fatalf("unexpected Everyone share response: %+v", reply.Message)
		}
		got := shareRights{reply.Message.Everyone, reply.Message.User, reply.Message.Read, reply.Message.Write}
		if !reflect.DeepEqual(got, *expected) {
			t.Fatalf("Everyone share differs from Frappe: %+v; want %+v", got, *expected)
		}
		return reply.Message.Name
	}
	check(siteA, alice, native.Before, "")
	check(siteA, bob, native.Before, "")
	const grant = `{"doctype":"Shared Draft","name":"draft-b","everyone":true}`
	request(siteA, http.MethodPost, api.ShareAddPath, bob, grant, 403, nil)
	request(siteA, http.MethodPut, api.PermissionsPath, demoActor,
		`{"user":"grantor@example.test","role":"Only Share","doctype":"Shared Draft","assigned":true,"share":true,"read":false}`, 200, nil)
	request(siteA, http.MethodPost, api.ShareAddPath, grantor, grant, 403, nil)
	name := set("read", 1, &native.Grant)
	writeGrant := strings.TrimSuffix(grant, "}") + `,"write":1}`
	request(siteA, http.MethodPut, api.PermissionsPath, demoActor,
		`{"user":"grantor@example.test","role":"Only Share","doctype":"Shared Draft","assigned":true,"share":true,"read":true}`, 200, nil)
	request(siteA, http.MethodPost, api.ShareAddPath, grantor, writeGrant, 403, nil)
	var addReply struct{ Message permission.DocShare }
	request(siteA, http.MethodPost, api.ShareAddPath, demoActor, grant, 200, &addReply)
	if (addReply.Message.Name == name) != native.SameRow || addReply.Message.User != nil || addReply.Message.Everyone != 1 {
		t.Fatalf("Everyone add must reuse the stored row: %+v", addReply.Message)
	}
	check(siteA, alice, native.Alice, "Shared draft")
	check(siteA, bob, native.Bob, "Shared draft")
	check(siteA, "Guest", native.Guest, "")
	check(siteB, bob, native.Before, "")
	var info struct {
		DocInfo permission.DocumentShareInfo `json:"docinfo"`
	}
	request(siteA, http.MethodGet, api.FormDocInfoPath+query, bob, "", 200, &info)
	if len(info.DocInfo.Shared) != 1 || info.DocInfo.Shared[0]["user"] != nil || info.DocInfo.Permissions["write"] != 0 {
		t.Fatalf("form info should carry the Everyone row apart from role access: %+v", info.DocInfo)
	}
	if bridge != nil {
		// Both events target the same list room. Only the shared record should
		// pass the per-delivery check.
		var authorization struct{ Deliver bool }
		request(siteA, http.MethodGet, api.RealtimeAuthorizePath+query+"&list=1", bob, "", 200, &authorization)
		if !authorization.Deliver {
			t.Fatal("shared record's list event was denied")
		}
		request(siteA, http.MethodGet, api.RealtimeAuthorizePath+"?doctype=Shared+Draft&name=draft-a&list=1", bob, "", 200, &authorization)
		if authorization.Deliver {
			t.Fatal("unshared record's list event was allowed")
		}
	}
	request(siteA, http.MethodPut, resource+"/"+visible, bob, `{"title":"Denied"}`, 403, nil)
	set("write", 1, &native.WriteGrant)
	if !native.WriteRecipient.Write {
		t.Fatal("oracle did not permit the Everyone write")
	}
	var saved struct{ Data map[string]any }
	request(siteA, http.MethodPut, resource+"/"+visible, bob, `{"title":"Edited through Everyone","private_note":"Changed"}`, 200, &saved)
	if saved.Data["title"] != native.Saved.Title || saved.Data["private_note"] != nil {
		t.Fatalf("Everyone write differs from Frappe: %+v", saved.Data)
	}
	var stored string
	if err := sites[siteA].Database.QueryRowContext(ctx, `SELECT private_note FROM "tabShared Draft" WHERE name = $1`, visible).Scan(&stored); err != nil || (stored == "Private") != native.Saved.ProtectedValuePreserved {
		t.Fatalf("protected note changed: %v %q", err, stored)
	}
	// Revoke the two Everyone rights separately and verify the individual grant survives.
	set("write", 0, &native.WriteRevoke)
	check(siteA, bob, native.AfterWriteRevoke, native.Saved.Title)
	request(siteA, http.MethodPut, resource+"/"+visible, bob, `{"title":"Denied"}`, 403, nil)
	request(siteA, http.MethodPost, api.ShareAddPath, demoActor, `{"doctype":"Shared Draft","name":"draft-b","user":"alice@example.test","write":1}`, 200, nil)
	set("read", 0, native.ReadRevoke)
	check(siteA, alice, native.AfterRevokeAlice, native.Saved.Title)
	request(siteA, http.MethodPut, resource+"/"+visible, alice, `{"title":"Edited through Everyone"}`, 200, nil)
	check(siteA, bob, native.AfterRevokeBob, "")
	if bridge != nil {
		request(siteA, http.MethodGet, api.RealtimeAuthorizePath+query+"&list=1", bob, "", 403, nil)
	}
}
