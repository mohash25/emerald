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
	"testing"
	"time"

	"emerald/internal/api"
)

// TestRolePermissionsOracle replays Read and Select grants, revocation, and isolation between two sites.
func TestRolePermissionsOracle(t *testing.T) {
	first, second, capture := os.Getenv("EMERALD_PERMISSION_DSN"), os.Getenv("EMERALD_PERMISSION_SITE_B_DSN"), os.Getenv("EMERALD_PERMISSION_ORACLE")
	if first == "" || second == "" || capture == "" {
		t.Skip("set both disposable permissions DSNs and the pinned oracle capture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	type response struct {
		Status int `json:"status"`
		Result any `json:"result,omitempty"`
	}
	var oracle map[string]map[string]response
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	const adminToken, readerToken = "permission-admin-fixture", "permission-reader-fixture"
	const target = `{"doctype":"DocType","name":"Permission Target","title_field":"title","show_title_field_in_link":1,"fields":[{"fieldname":"title","fieldtype":"Data"},{"fieldname":"private_note","fieldtype":"Data"}]}`
	const source = `{"doctype":"DocType","name":"Permission Source","fields":[{"fieldname":"target","fieldtype":"Link","options":"Permission Target"}]}`
	// Create the same protected fixture on each site's independent router.
	setup := func(dsn, host string) (http.Handler, string) {
		t.Helper()
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		router, err := buildDemo(ctx, db, host, adminToken, readerToken, nil, []byte(target), []byte(source))
		if err != nil {
			t.Fatal(err)
		}
		reply, status := requestDemo(t, ctx, router, http.MethodPost, "http://"+host+"/api/resource/Permission%20Target", adminToken,
			`{"title":"Paper A4","private_note":"Internal detail"}`)
		if status != 200 {
			t.Fatalf("seed %s: HTTP %d %+v", host, status, reply)
		}
		return router, reply.Data["name"].(string)
	}
	const primaryHost, otherHost = "permissions.test", "permissions-other.test"
	router, name := setup(first, primaryHost)
	other, otherName := setup(second, otherHost)

	// Collect the recipient's list, named read, and Link lookup decisions.
	observe := func(router http.Handler, host, name string) map[string]response {
		t.Helper()
		root := "http://" + host
		base := root + "/api/resource/Permission%20Target"
		read, status := requestDemo(t, ctx, router, http.MethodGet, base+"/"+name, readerToken, "")
		named := response{Status: status, Result: read.Data["private_note"]}

		args := url.Values{"fields": {`["name","title","private_note"]`}}
		// The list endpoint returns an array under data.
		request := httptest.NewRequestWithContext(ctx, http.MethodGet, base+"?"+args.Encode(), nil)
		request.Header.Set("Authorization", "Bearer "+readerToken)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		list := response{Status: recorder.Code}
		if recorder.Code == 200 {
			var reply struct{ Data []any }
			if err := json.Unmarshal(recorder.Body.Bytes(), &reply); err != nil {
				t.Fatal(err)
			}
			for _, row := range reply.Data {
				delete(row.(map[string]any), "name")
			}
			list.Result = reply.Data
		}
		args = url.Values{"doctype": {"Permission Target"}, "reference_doctype": {"Permission Source"}, "link_fieldname": {"target"}, "txt": {"Paper"}}
		search, status := requestDemo(t, ctx, router, http.MethodGet, root+api.LinkSearchPath+"?"+args.Encode(), readerToken, "")
		link := response{Status: status}
		if status == 200 {
			var matches []struct{ Label string }
			if err := json.Unmarshal(search.Message, &matches); err != nil {
				t.Fatal(err)
			}
			labels := []any{}
			for _, match := range matches {
				labels = append(labels, match.Label)
			}
			link.Result = labels
		}
		return map[string]response{"read": named, "list": list, "link": link}
	}
	// Compare a grant or revocation phase with the matching native observations.
	check := func(phase string, actual map[string]response) {
		t.Helper()
		if !reflect.DeepEqual(actual, oracle[phase]) {
			t.Fatalf("%s differs from oracle: got %+v, want %+v", phase, actual, oracle[phase])
		}
	}

	address := "http://" + primaryHost + api.PermissionsPath
	const selectGrant = `{"user":"purchaser@example.test","role":"Purchasing User","doctype":"Permission Target","assigned":true,"select":true}`
	const readGrant = `{"user":"purchaser@example.test","role":"Purchasing User","doctype":"Permission Target","assigned":true,"read":true}`
	const revoke = `{"user":"purchaser@example.test","role":"Purchasing User","doctype":"Permission Target","assigned":true}`
	// Submit a role grant through the primary site's administration endpoint.
	apply := func(payload string) {
		t.Helper()
		reply, status := requestDemo(t, ctx, router, http.MethodPut, address, adminToken, payload)
		if status != http.StatusOK {
			t.Fatalf("save permission settings: HTTP %d %+v", status, reply)
		}
	}

	check("before", observe(router, primaryHost, name))
	_, status := requestDemo(t, ctx, router, http.MethodPut, address, readerToken, readGrant)
	if status != http.StatusForbidden {
		t.Fatalf("ordinary user could edit permission rules: HTTP %d", status)
	}
	apply(selectGrant)
	check("select", observe(router, primaryHost, name))
	apply(readGrant)
	check("read", observe(router, primaryHost, name))
	check("other", observe(other, otherHost, otherName))
	apply(revoke)
	check("revoked", observe(router, primaryHost, name))
}
