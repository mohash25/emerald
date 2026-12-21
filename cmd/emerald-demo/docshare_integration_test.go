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
	"sort"
	"strings"
	"testing"
	"time"

	"emerald/internal/api"
	"emerald/internal/permission"
	"emerald/internal/realtime"
)

// TestDocShareOracle checks individual shares, protected fields and site isolation.
func TestDocShareOracle(t *testing.T) {
	first, second, capture := os.Getenv("EMERALD_DOCSHARE_DSN"), os.Getenv("EMERALD_DOCSHARE_SITE_B_DSN"), os.Getenv("EMERALD_DOCSHARE_ORACLE")
	if first == "" || second == "" || capture == "" {
		t.Skip("set both disposable DocShare DSNs and the native oracle capture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	type response struct {
		Status int `json:"status"`
		Result any `json:"result,omitempty"`
	}
	var native struct {
		Before, Shared, Revoked, Restricted map[string]response
		RestrictedShared                    map[string]response `json:"restricted_shared"`
		ForbiddenGrant                      response            `json:"forbidden_grant"`
		ForbiddenRevoke                     response            `json:"forbidden_revoke"`
		WriteDenied                         response            `json:"write_denied"`
		Shape                               map[string]any
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &native); err != nil {
		t.Fatal(err)
	}
	const admin, reader = "docshare-admin-fixture", "docshare-reader-fixture"
	const targetType, sourceType = "Shared Order", "Share Source"
	const target = "/api/resource/Shared%20Order"
	const company = "/api/resource/Share%20Company"
	const grantor = "grantor@example.test"
	const key = "docshare-oracle-fixture-realtime-key"
	var bridge *realtime.Bridge
	if redisURL := os.Getenv("EMERALD_PERMISSION_REDIS_URL"); redisURL != "" {
		bridge, err = realtime.NewBridge(12345, key, redisURL, "emerald:test:docshare")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { bridge.Close() })
	}
	type site struct {
		router               http.Handler
		db                   *sql.DB
		host, a, b, companyB string
	}
	// Call the HTTP method as the selected actor and assert its status.
	call := func(site site, method, path, token, payload string, want int) demoReply {
		t.Helper()
		reply, code := requestDemo(t, ctx, site.router, method, "http://"+site.host+path, token, payload)
		if code != want {
			t.Fatalf("%s %s got HTTP %d %+v, want %d", method, path, code, reply, want)
		}
		return reply
	}
	// Seed the site's document, Link targets and permission-enabled router.
	setup := func(dsn, host string) site {
		t.Helper()
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		router, err := buildDemo(ctx, db, host, admin, reader, bridge,
			[]byte(`{"doctype":"DocType","name":"Share Company","fields":[{"fieldname":"title","fieldtype":"Data"}]}`),
			[]byte(`{"doctype":"DocType","name":"Shared Order","title_field":"title","show_title_field_in_link":1,"fields":[{"fieldname":"title","fieldtype":"Data"},{"fieldname":"restricted","fieldtype":"Data","permlevel":1},{"fieldname":"company","fieldtype":"Link","options":"Share Company"}]}`),
			[]byte(`{"doctype":"DocType","name":"Share Source","fields":[{"fieldname":"target","fieldtype":"Link","options":"Shared Order"}]}`))
		if err != nil {
			t.Fatal(err)
		}
		result := site{router: router, db: db, host: host, a: "order-a", b: "order-b"}
		ca := call(result, http.MethodPost, company, admin, `{"title":"Company A"}`, 200).Data["name"].(string)
		result.companyB = call(result, http.MethodPost, company, admin, `{"title":"Company B"}`, 200).Data["name"].(string)
		if _, err := db.ExecContext(ctx, `INSERT INTO "tabShared Order" (name, title, restricted, company, owner)
			VALUES ('order-a', 'Order A', 'Private', $1, $3), ('order-b', 'Order B', NULL, $2, $3)`,
			ca, result.companyB, demoActor); err != nil {
			t.Fatal(err)
		}
		return result
	}
	a := setup(first, "docshare.test")
	b := setup(second, "docshare-b.test")
	// Normalize the recipient's read, list and Link responses for the oracle comparison.
	observe := func(site site) map[string]response {
		t.Helper()
		root := "http://" + site.host
		record, code := requestDemo(t, ctx, site.router, http.MethodGet, root+target+"/"+site.a, reader, "")
		read := response{Status: code}
		if code == 200 {
			_, restricted := record.Data["restricted"]
			read.Result = map[string]any{"title": record.Data["title"], "restricted": restricted}
		}
		second, code := requestDemo(t, ctx, site.router, http.MethodGet, root+target+"/"+site.b, reader, "")
		other := response{Status: code, Result: second.Data["title"]}

		args := url.Values{"fields": {`["title","restricted"]`}}
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, root+target+"?"+args.Encode(), nil)
		req.Header.Set("Authorization", "Bearer "+reader)
		recorder := httptest.NewRecorder()
		site.router.ServeHTTP(recorder, req)
		list := response{Status: recorder.Code}
		if recorder.Code == 200 {
			var rows struct{ Data []map[string]any }
			if err := json.Unmarshal(recorder.Body.Bytes(), &rows); err != nil {
				t.Fatal(err)
			}
			titles := []string{}
			for _, row := range rows.Data {
				if _, found := row["restricted"]; found {
					t.Fatalf("list leaked a restricted value: %+v", row)
				}
				titles = append(titles, row["title"].(string))
			}
			sort.Strings(titles)
			names := []any{}
			for _, title := range titles {
				names = append(names, title)
			}
			list.Result = names
		}
		args = url.Values{"doctype": {targetType}, "reference_doctype": {sourceType}, "link_fieldname": {"target"}, "txt": {"Order"}}
		reply, code := requestDemo(t, ctx, site.router, http.MethodGet, root+api.LinkSearchPath+"?"+args.Encode(), reader, "")
		link := response{Status: code}
		if code == 200 {
			var suggestions []struct{ Label string }
			if err := json.Unmarshal(reply.Message, &suggestions); err != nil {
				t.Fatal(err)
			}
			labels := []string{}
			for _, suggestion := range suggestions {
				labels = append(labels, suggestion.Label)
			}
			sort.Strings(labels)
			names := []any{}
			for _, label := range labels {
				names = append(names, label)
			}
			link.Result = names
		}
		return map[string]response{"read": read, "other": other, "list": list, "link": link}
	}
	// Compare every public read route for the current grant.
	check := func(label string, site site, expected map[string]response) {
		t.Helper()
		if got := observe(site); !reflect.DeepEqual(got, expected) {
			t.Fatalf("%s differs from oracle: got %+v, want %+v", label, got, expected)
		}
	}
	// Replay the authorization request made by the realtime sidecar.
	checkEvent := func(query string, want int, deliver *bool) {
		t.Helper()
		if bridge == nil {
			return
		}
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "http://"+a.host+api.RealtimeAuthorizePath+"?"+query, nil)
		req.Header.Set("Authorization", "Bearer "+reader)
		req.Header.Set("X-Emerald-Realtime-Key", key)
		response := httptest.NewRecorder()
		a.router.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("event check %s returned %d, want %d", query, response.Code, want)
		}
		if deliver != nil {
			var body struct{ Deliver *bool }
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Deliver == nil || *body.Deliver != *deliver {
				t.Fatalf("list delivery: %s (%v)", response.Body.String(), err)
			}
		}
	}

	const formA = `{"doctype":"Shared Order","name":"order-a","user":"purchaser@example.test"}`
	const revokeA = `{"doctype":"Shared Order","name":"order-a","user":"purchaser@example.test","permission_to":"read","value":0}`
	check("before", a, native.Before)
	call(a, http.MethodPost, api.ShareAddPath, reader, formA, native.ForbiddenGrant.Status)

	if _, err := a.db.ExecContext(ctx, `INSERT INTO "tabUser" (name,email) VALUES ($1,$1)`, grantor); err != nil {
		t.Fatal(err)
	}
	call(a, http.MethodPut, api.PermissionsPath, admin,
		`{"user":"grantor@example.test","role":"Share Grantor","assigned":true,"doctype":"Shared Order","read":true,"share":true}`, 200)
	engine, err := permission.NewEngine(a.host, a.db, demoActor)
	if err != nil {
		t.Fatal(err)
	}
	share, err := engine.AddShare(ctx, grantor, targetType, a.a, permission.ShareTarget{User: demoReader}, permission.ShareRights{})
	if err != nil {
		t.Fatal(err)
	}
	if shape := map[string]any{"doctype": share.Doctype, "named": share.Name != "", "user": share.User != nil && *share.User == demoReader,
		"target": share.ShareName == a.a, "read": share.Read == 1, "write": share.Write == 1}; !reflect.DeepEqual(shape, native.Shape) {
		t.Fatalf("stored share differs from oracle: %+v", shape)
	}
	repeated := call(a, http.MethodPost, api.ShareAddPath, admin, formA, 200)
	var existing permission.DocShare
	if err := json.Unmarshal(repeated.Message, &existing); err != nil || existing.Name != share.Name {
		t.Fatalf("repeat share did not reuse named record: %+v (%v)", existing, err)
	}
	check("shared", a, native.Shared)
	check("site isolation", b, native.Before)
	call(a, http.MethodPut, target+"/"+a.a, reader, `{"title":"Denied"}`, native.WriteDenied.Status)
	call(a, http.MethodPost, api.ShareSetPermissionPath, reader, revokeA, native.ForbiddenRevoke.Status)
	yes, no := true, false
	checkEvent("doctype=Shared+Order&name=order-a", 200, nil)
	checkEvent("doctype=Shared+Order&list=1&name=order-a", 200, &yes)
	checkEvent("doctype=Shared+Order&list=1&name=order-b", 200, &no)
	call(a, http.MethodPost, api.ShareSetPermissionPath, admin, revokeA, 200)
	check("revoked", a, native.Revoked)
	checkEvent("doctype=Shared+Order&name=order-a", 403, nil)

	if writeCapture := os.Getenv("EMERALD_WRITE_SHARE_ORACLE"); writeCapture != "" {
		type decision struct {
			Allowed bool
			Result  map[string]string
		}
		type docInfo struct {
			Permissions map[string]int
			Shared      []permission.DocShare
		}
		var writeNative struct {
			GrantorDocInfo                   docInfo  `json:"grantor_docinfo"`
			RecipientDocInfo                 docInfo  `json:"recipient_docinfo"`
			RecipientDocInfoAfterRevokeWrite docInfo  `json:"recipient_docinfo_after_revoke_write"`
			UnreadableDocInfo                decision `json:"unreadable_docinfo"`
			UnreadableUsers                  []any    `json:"unreadable_users"`
			MutationKeys                     []string `json:"mutation_keys"`
			ShareRowKeys                     []string `json:"share_row_keys"`
			Grant                            *permission.DocShare
			GrantWithoutWrite                decision             `json:"grant_without_write"`
			SharedEdit                       decision             `json:"shared_edit"`
			OtherEdit                        decision             `json:"other_edit"`
			RevokeWrite                      *permission.DocShare `json:"revoke_write"`
			SetWriteOnRead                   *permission.DocShare `json:"set_write_on_read"`
			RevokeRead                       *permission.DocShare `json:"revoke_read"`
			ReadAfterRevokeWrite             bool                 `json:"read_after_revoke_write"`
			EditAfterRevokeWrite             decision             `json:"edit_after_revoke_write"`
			ReadAfterRevokeRead              bool                 `json:"read_after_revoke_read"`
			EditAfterRevokeRead              decision             `json:"edit_after_revoke_read"`
		}
		raw, err := os.ReadFile(writeCapture)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &writeNative); err != nil {
			t.Fatal(err)
		}
		// Translate the native record access decision to a resource status.
		status := func(allowed bool) int {
			if allowed {
				return 200
			}
			return 403
		}
		if _, err := engine.AddShare(ctx, grantor, targetType, a.a, permission.ShareTarget{User: demoReader}, permission.ShareRights{Write: true}); (err == nil) != writeNative.GrantWithoutWrite.Allowed {
			t.Fatalf("grant without Write differs from oracle: %v", err)
		}
		query := "?" + url.Values{"doctype": {targetType}, "name": {a.a}}.Encode()
		// Compare the role decisions and share rows that Desk uses separately.
		checkInfo := func(site site, token string, want docInfo) {
			t.Helper()
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "http://"+site.host+api.FormDocInfoPath+query, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			site.router.ServeHTTP(response, req)
			var reply struct{ DocInfo docInfo }
			if err := json.Unmarshal(response.Body.Bytes(), &reply); err != nil || response.Code != 200 {
				t.Fatalf("docinfo HTTP %d: %s (%v)", response.Code, response.Body.String(), err)
			}
			if !reflect.DeepEqual(reply.DocInfo.Permissions, want.Permissions) || len(reply.DocInfo.Shared) != len(want.Shared) {
				t.Fatalf("docinfo differs: %+v, want %+v", reply.DocInfo, want)
			}
			for i, got := range reply.DocInfo.Shared {
				if got.Read != want.Shared[i].Read || got.Write != want.Shared[i].Write {
					t.Fatalf("docinfo share differs: %+v, want %+v", got, want.Shared[i])
				}
			}
		}
		// Compare the row shape with the documented custom-permission exclusion.
		checkKeys := func(raw json.RawMessage, expected []string) {
			t.Helper()
			var row map[string]any
			if err := json.Unmarshal(raw, &row); err != nil {
				t.Fatal(err)
			}
			var keys []string
			for key := range row {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			var supported []string
			for _, key := range expected {
				// DocShare's custom permission columns belong to Permission Type.
				if key != "impersonate" {
					supported = append(supported, key)
				}
			}
			if !reflect.DeepEqual(keys, supported) {
				t.Fatalf("DocShare response keys: %v, want %v", keys, supported)
			}
		}
		// Check that unreadable records deny form info and return an empty share list.
		checkNoRead := func(site site) {
			t.Helper()
			call(site, http.MethodGet, api.FormDocInfoPath+query, reader, "", status(writeNative.UnreadableDocInfo.Allowed))
			shares := call(site, http.MethodGet, api.ShareUsersPath+query, reader, "", 200)
			var result []any
			if err := json.Unmarshal(shares.Message, &result); err != nil || !reflect.DeepEqual(result, writeNative.UnreadableUsers) {
				t.Fatalf("unreadable share list: %s (%v)", shares.Message, err)
			}
		}
		checkNoRead(a)
		// Check the stored rights and return the row name for reuse checks.
		assertShare := func(message json.RawMessage, want *permission.DocShare) string {
			t.Helper()
			if want == nil && len(message) == 0 {
				return ""
			}
			var got *permission.DocShare
			if err := json.Unmarshal(message, &got); err != nil {
				t.Fatal(err)
			}
			if want == nil && got == nil {
				return ""
			}
			if got == nil || want == nil || got.Read != want.Read || got.Write != want.Write {
				t.Fatalf("share differs from oracle: got %+v, want %+v", got, want)
			}
			return got.Name
		}
		writeForm := strings.TrimSuffix(formA, "}") + `,"write":true}`
		grant := call(a, http.MethodPost, api.ShareAddPath, admin, writeForm, 200)
		name := assertShare(grant.Message, writeNative.Grant)
		checkKeys(grant.Message, writeNative.MutationKeys)
		if len(name) != 10 {
			t.Fatalf("expected a hash-named DocShare, got %q", name)
		}
		uiShares := call(a, http.MethodGet, api.ShareUsersPath+query, reader, "", 200)
		var rows []json.RawMessage
		if err := json.Unmarshal(uiShares.Message, &rows); err != nil || len(rows) != 1 {
			t.Fatalf("share list: %s (%v)", uiShares.Message, err)
		}
		checkKeys(rows[0], writeNative.ShareRowKeys)
		checkInfo(a, admin, writeNative.GrantorDocInfo)
		checkInfo(a, reader, writeNative.RecipientDocInfo)
		checkNoRead(b)
		call(b, http.MethodPut, target+"/"+b.a, reader, `{"title":"Denied"}`, 403)
		edit := call(a, http.MethodPut, target+"/"+a.a, reader, `{"title":"Updated","restricted":"changed"}`, status(writeNative.SharedEdit.Allowed))
		if edit.Data["title"] != writeNative.SharedEdit.Result["title"] || edit.Data["restricted"] != nil {
			t.Fatalf("shared write response: %+v", edit.Data)
		}
		var value string
		if err := a.db.QueryRowContext(ctx, `SELECT restricted FROM "tabShared Order" WHERE name = $1`, a.a).Scan(&value); err != nil || value != "Private" {
			t.Fatalf("share changed a protected field: %q (%v)", value, err)
		}
		call(a, http.MethodPut, target+"/"+a.b, reader, `{"title":"Denied"}`, status(writeNative.OtherEdit.Allowed))
		revokeWrite := strings.Replace(revokeA, `"read"`, `"write"`, 1)
		if got := assertShare(call(a, http.MethodPost, api.ShareSetPermissionPath, admin, revokeWrite, 200).Message, writeNative.RevokeWrite); got != name {
			t.Fatal("revoking Write replaced the share")
		}
		call(a, http.MethodGet, target+"/"+a.a, reader, "", status(writeNative.ReadAfterRevokeWrite))
		checkInfo(a, reader, writeNative.RecipientDocInfoAfterRevokeWrite)
		call(a, http.MethodPut, target+"/"+a.a, reader, `{"title":"Denied"}`, status(writeNative.EditAfterRevokeWrite.Allowed))
		grantWrite := strings.Replace(revokeWrite, `"value":0`, `"value":1`, 1)
		assertShare(call(a, http.MethodPost, api.ShareSetPermissionPath, admin, grantWrite, 200).Message, writeNative.SetWriteOnRead)
		assertShare(call(a, http.MethodPost, api.ShareSetPermissionPath, admin, revokeA, 200).Message, writeNative.RevokeRead)
		call(a, http.MethodGet, target+"/"+a.a, reader, "", status(writeNative.ReadAfterRevokeRead))
		call(a, http.MethodPut, target+"/"+a.a, reader, `{"title":"Denied"}`, status(writeNative.EditAfterRevokeRead.Allowed))
		call(a, http.MethodPut, target+"/"+a.a, admin, `{"title":"Order A"}`, 200)
	}

	call(a, http.MethodPut, api.PermissionsPath, admin,
		`{"user":"purchaser@example.test","role":"Shared Order Reader","assigned":true,"doctype":"Shared Order","read":true,"write":{"allowed":true}}`, 200)
	call(a, http.MethodPut, api.UserPermissionsPath, admin, `{"user":"purchaser@example.test","allow":"Share Company","for_value":"`+a.companyB+`","allowed":true}`, 200)
	check("restricted", a, native.Restricted)
	call(a, http.MethodPost, api.ShareAddPath, admin, formA, 200)
	check("restricted and shared", a, native.RestrictedShared)
	call(a, http.MethodPut, target+"/"+a.a, reader, `{"title":"Denied"}`, 403)
}
