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

// TestFieldPermissionsOracle checks protected parent and child fields across read, write, and query paths.
func TestFieldPermissionsOracle(t *testing.T) {
	first, second, capture := os.Getenv("EMERALD_FIELD_PERMISSION_DSN"), os.Getenv("EMERALD_FIELD_PERMISSION_SITE_B_DSN"), os.Getenv("EMERALD_FIELD_PERMISSION_ORACLE")
	if first == "" || second == "" || capture == "" {
		t.Skip("set both disposable permission DSNs and the field permission oracle capture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	type visibility struct{ Parent, Child bool }
	type values struct {
		Parent        *string `json:"parent"`
		Child         *string `json:"child"`
		Title, Detail string
	}
	var oracle struct {
		BasicRead            visibility       `json:"basic_read"`
		BasicList            []map[string]any `json:"basic_list"`
		BasicCreateStatus    int              `json:"basic_create_status"`
		BasicCreateStored    values           `json:"basic_create_stored"`
		BasicUpdateStatus    int              `json:"basic_update_status"`
		BasicUpdateStored    values           `json:"basic_update_stored"`
		BasicUpdateResponse  visibility       `json:"basic_update_response"`
		ReadOnly             visibility       `json:"read_only"`
		ReadOnlyUpdateStatus int              `json:"read_only_update_status"`
		ReadOnlyStored       values           `json:"read_only_stored"`
		WriteOnlyStatus      int              `json:"write_only_status"`
		WriteOnlyResponse    visibility       `json:"write_only_response"`
		WriteOnlyStored      values           `json:"write_only_stored"`
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}

	const admin, reader = "field-admin-fixture", "field-reader-fixture"
	const primaryHost, otherHost = "fields.test", "fields-other.test"
	const target = "/api/resource/Field%20Parent"
	const role = "Field Reviewer"
	// Build the parent and child permission fixtures on one isolated site.
	setup := func(dsn, host string) http.Handler {
		t.Helper()
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		router, err := buildDemo(ctx, db, host, admin, reader, nil, []byte(`{"doctype":"DocType","name":"Field Seed","fields":[]}`))
		if err != nil {
			t.Fatal(err)
		}
		for _, draft := range []string{
			`{"name":"Field Child","module":"Emerald Reference","istable":1,"fields":[{"fieldname":"detail","fieldtype":"Data","label":"Detail"},{"fieldname":"restricted","fieldtype":"Data","label":"Restricted","permlevel":1}]}`,
			`{"name":"Field Parent","module":"Emerald Reference","title_field":"restricted","show_title_field_in_link":1,"fields":[{"fieldname":"title","fieldtype":"Data","label":"Title"},{"fieldname":"restricted","fieldtype":"Data","label":"Restricted","permlevel":1},{"fieldname":"lines","fieldtype":"Table","label":"Lines","options":"Field Child"}]}`,
			`{"name":"Field Source","module":"Emerald Reference","fields":[{"fieldname":"target","fieldtype":"Link","label":"Target","options":"Field Parent"}]}`,
		} {
			reply, status := requestDemo(t, ctx, router, http.MethodPost, "http://"+host+"/api/resource/DocType", admin, draft)
			if status != 200 {
				t.Fatalf("author %s: HTTP %d %+v", draft, status, reply)
			}
		}
		return router
	}
	router := setup(first, primaryHost)
	other := setup(second, otherHost)
	// Send a request to the given site and assert the expected response status.
	call := func(router http.Handler, host, method, path, token, payload string, want int) demoReply {
		t.Helper()
		reply, status := requestDemo(t, ctx, router, method, "http://"+host+path, token, payload)
		if status != want {
			t.Fatalf("%s %s%s: HTTP %d %+v, want %d", method, host, path, status, reply, want)
		}
		return reply
	}
	// Use the primary site's router for the main permission sequence.
	do := func(method, path, token, payload string, status int) demoReply {
		t.Helper()
		return call(router, primaryHost, method, path, token, payload, status)
	}
	// Change the selected role's Read and Write grants at one field level.
	grant := func(router http.Handler, host string, level int, read, write bool, code int) {
		t.Helper()
		settings := map[string]any{"user": demoReader, "role": role, "doctype": "Field Parent",
			"assigned": true, "permlevel": level, "read": read, "write": map[string]bool{"allowed": write}}
		if level == 0 {
			settings["create"] = true
		}
		body, err := json.Marshal(settings)
		if err != nil {
			t.Fatal(err)
		}
		call(router, host, http.MethodPut, api.PermissionsPath, admin, string(body), code)
	}
	// Find the saved child row used for the protected field comparison.
	line := func(reply demoReply) map[string]any {
		t.Helper()
		rows, ok := reply.Data["lines"].([]any)
		if !ok || len(rows) != 1 {
			t.Fatalf("expected one visible child row: %+v", reply)
		}
		return rows[0].(map[string]any)
	}
	// Record whether the response includes each protected field.
	visible := func(reply demoReply) visibility {
		_, parent := reply.Data["restricted"]
		_, child := line(reply)["restricted"]
		return visibility{parent, child}
	}
	// Represent the nullable value without confusing an omitted field with an empty string.
	asString := func(value any) *string {
		if text, ok := value.(string); ok {
			return &text
		}
		return nil
	}
	// Read the record as the administrator to compare the actual parent and child values.
	stored := func(path string) values {
		t.Helper()
		reply := do(http.MethodGet, path, admin, "", 200)
		row := line(reply)
		return values{Parent: asString(reply.Data["restricted"]), Child: asString(row["restricted"]),
			Title: reply.Data["title"].(string), Detail: row["detail"].(string)}
	}
	// Assert the persisted field values independently of the recipient's projection.
	checkStored := func(path string, want values) {
		t.Helper()
		if got := stored(path); !reflect.DeepEqual(got, want) {
			t.Fatalf("stored fields differ for %s: got %+v, want %+v", path, got, want)
		}
	}

	const originalData = `{"title":"Initial","restricted":"Parent secret","lines":[{"detail":"Initial row","restricted":"Child secret"}]}`
	original := do(http.MethodPost, target, admin, originalData, 200)
	path := target + "/" + original.Data["name"].(string)
	child := line(original)["name"].(string)
	otherRecord := call(other, otherHost, http.MethodPost, target, admin, originalData, 200)
	grant(router, primaryHost, 1, true, true, http.StatusBadRequest)
	grant(router, primaryHost, 0, true, true, 200)
	grant(other, otherHost, 0, true, true, 200)
	if got := visible(do(http.MethodGet, path, reader, "", 200)); got != oracle.BasicRead {
		t.Fatalf("initial Read visibility differs from oracle: %+v", got)
	}

	query := url.Values{"fields": {`["title","restricted"]`}}
	request := httptest.NewRequestWithContext(ctx, http.MethodGet, "http://"+primaryHost+target+"?"+query.Encode(), nil)
	request.Header.Set("Authorization", "Bearer "+reader)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	var list struct{ Data []map[string]any }
	if err := json.Unmarshal(recorder.Body.Bytes(), &list); recorder.Code != 200 || err != nil || !reflect.DeepEqual(list.Data, oracle.BasicList) {
		t.Fatalf("basic list differs from oracle: %d %+v (%v)", recorder.Code, list.Data, err)
	}
	// Compare the visible Link suggestion after changing field Read access.
	search := func(want string) {
		t.Helper()
		query := url.Values{"doctype": {"Field Parent"}, "reference_doctype": {"Field Source"}, "link_fieldname": {"target"}, "txt": {"Parent secret"}}
		reply := do(http.MethodGet, api.LinkSearchPath+"?"+query.Encode(), reader, "", 200)
		var matches []struct{ Label string }
		if err := json.Unmarshal(reply.Message, &matches); err != nil {
			t.Fatal(err)
		}
		if (want == "" && len(matches) != 0) || (want != "" && (len(matches) != 1 || matches[0].Label != want)) {
			t.Fatalf("unexpected restricted Link lookup: %+v", matches)
		}
	}
	search("")

	created := do(http.MethodPost, target, reader, `{"title":"New","restricted":"Rejected parent","lines":[{"detail":"New row","restricted":"Submitted child"}]}`, oracle.BasicCreateStatus)
	wantNew := oracle.BasicCreateStored
	// Emerald discards restricted child inputs on new rows as well as parents.
	wantNew.Child = nil
	checkStored(target+"/"+created.Data["name"].(string), wantNew)
	// Submit both regular and protected values in a single update.
	change := func(title, parentValue, childValue string, code int) demoReply {
		t.Helper()
		body, err := json.Marshal(map[string]any{"title": title, "restricted": parentValue,
			"lines": []map[string]string{{"name": child, "detail": title + " row", "restricted": childValue}}})
		if err != nil {
			t.Fatal(err)
		}
		return do(http.MethodPut, path, reader, string(body), code)
	}
	if got := visible(change("Basic", "Rejected parent", "Rejected child", oracle.BasicUpdateStatus)); got != oracle.BasicUpdateResponse {
		t.Fatalf("basic update response differs from oracle: %+v", got)
	}
	checkStored(path, oracle.BasicUpdateStored)

	grant(router, primaryHost, 1, true, false, 200)
	if got := visible(do(http.MethodGet, path, reader, "", 200)); got != oracle.ReadOnly {
		t.Fatalf("Read-only visibility differs from oracle: %+v", got)
	}
	search("Parent secret")
	if got := visible(call(other, otherHost, http.MethodGet, target+"/"+otherRecord.Data["name"].(string), reader, "", 200)); got != oracle.BasicRead {
		t.Fatalf("field grant crossed sites: %+v", got)
	}
	change("Read only", "Denied parent", "Denied child", oracle.ReadOnlyUpdateStatus)
	checkStored(path, oracle.ReadOnlyStored)

	grant(router, primaryHost, 1, false, true, 200)
	if got := visible(change("Write only", "New parent secret", "New child secret", oracle.WriteOnlyStatus)); got != oracle.WriteOnlyResponse {
		t.Fatalf("Write-only response differs from oracle: %+v", got)
	}
	checkStored(path, oracle.WriteOnlyStored)
	grant(router, primaryHost, 1, false, false, 200)
	checkStored(path, oracle.WriteOnlyStored)
}
