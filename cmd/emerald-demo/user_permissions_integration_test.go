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
	"testing"
	"time"

	"emerald/internal/api"
	"emerald/internal/cache"
	"emerald/internal/realtime"

	"github.com/redis/go-redis/v9"
)

// TestUserPermissionsOracle compares scoped and global linked-record restrictions with the pinned runtime.
func TestUserPermissionsOracle(t *testing.T) {
	first, second, capture := os.Getenv("EMERALD_USER_PERMISSION_DSN"), os.Getenv("EMERALD_USER_PERMISSION_SITE_B_DSN"), os.Getenv("EMERALD_USER_PERMISSION_ORACLE")
	if first == "" || second == "" || capture == "" {
		t.Skip("set both disposable User Permission databases and the oracle capture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	type state struct {
		Purchase     []string
		Other        []string
		Company      []string
		PurchaseLink []string `json:"purchase_lookup"`
		OtherLink    []string `json:"other_lookup"`
		ReadB        int      `json:"read_b"`
		ReadEmpty    int      `json:"read_empty"`
		ReadCompanyB int      `json:"read_company_b"`
	}
	var oracle struct {
		Before, Scoped, Global, Removed state
		CreateDenied                    int `json:"create_denied"`
		UpdateDenied                    int `json:"update_denied"`
		DeleteDenied                    int `json:"delete_denied"`
		Unchanged                       bool
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	var redisCache *redis.Client
	if redisURL := os.Getenv("EMERALD_CACHE_TEST_REDIS_URL"); redisURL != "" {
		redisCache, err = cache.Open(redisURL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { redisCache.Close() })
	}
	const realtimeKey = "user-permission-fixture-realtime-key"
	var bridge *realtime.Bridge
	if redisURL := os.Getenv("EMERALD_PERMISSION_REDIS_URL"); redisURL != "" {
		bridge, err = realtime.NewBridge(12345, realtimeKey, redisURL, "emerald:test:user-permissions")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { bridge.Close() })
	}
	const admin, buyer = "user-permission-admin", "user-permission-buyer"
	const company = "/api/resource/Scope%20Company"
	const purchase = "/api/resource/Scope%20Purchase"
	const other = "/api/resource/Scope%20Other"

	type testSite struct {
		router                            http.Handler
		host, a, b, orderA, orderB, blank string
	}
	// Send an authenticated API request to the selected test site and check its status.
	call := func(site testSite, method, path, token, body string, want int) demoReply {
		t.Helper()
		reply, status := requestDemo(t, ctx, site.router, method, "http://"+site.host+path, token, body)
		if status != want {
			t.Fatalf("%s %s%s: HTTP %d %+v, want %d", method, site.host, path, status, reply, want)
		}
		return reply
	}
	// Seed the linked fixtures and permission engine for a single site.
	setup := func(dsn, host string) testSite {
		t.Helper()
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		router, err := buildDemoWithCache(ctx, db, host, admin, buyer, bridge, redisCache,
			[]byte(`{"doctype":"DocType","name":"Scope Company","title_field":"title","show_title_field_in_link":1,"fields":[{"fieldname":"title","fieldtype":"Data"}]}`),
			[]byte(`{"doctype":"DocType","name":"Scope Purchase","fields":[{"fieldname":"title","fieldtype":"Data"},{"fieldname":"company","fieldtype":"Link","options":"Scope Company"}]}`),
			[]byte(`{"doctype":"DocType","name":"Scope Other","fields":[{"fieldname":"title","fieldtype":"Data"},{"fieldname":"company","fieldtype":"Link","options":"Scope Company"}]}`))
		if err != nil {
			t.Fatal(err)
		}
		site := testSite{router: router, host: host}
		for _, name := range []string{"Scope Company", "Scope Purchase", "Scope Other"} {
			call(site, http.MethodPut, api.PermissionsPath, admin,
				`{"user":"purchaser@example.test","role":"Scope Buyer","assigned":true,"doctype":"`+name+`","read":true,"create":true,"write":{"allowed":true},"delete":{"allowed":true}}`, 200)
		}
		// Identical names on both sites make the cross-site check independent
		// of generated IDs.
		if _, err := db.ExecContext(ctx, `INSERT INTO "tabScope Company" (name, owner, title) VALUES
			('company-a', $1, 'Company A'), ('company-b', $1, 'Company B')`, demoActor); err != nil {
			t.Fatal(err)
		}
		site.a, site.b = "company-a", "company-b"
		site.orderA = call(site, http.MethodPost, purchase, admin, `{"title":"Order A","company":"company-a"}`, 200).Data["name"].(string)
		site.orderB = call(site, http.MethodPost, purchase, admin, `{"title":"Order B","company":"company-b"}`, 200).Data["name"].(string)
		site.blank = call(site, http.MethodPost, purchase, admin, `{"title":"Order Empty"}`, 200).Data["name"].(string)
		call(site, http.MethodPost, other, admin, `{"title":"Other B","company":"company-b"}`, 200)
		return site
	}
	site := setup(first, "user-permissions.test")
	siteB := setup(second, "user-permissions-other.test")

	// Collect the permitted names for the requested list page.
	list := func(site testSite, path string, pageSize string) []string {
		t.Helper()
		query := url.Values{"fields": {`["title"]`}, "limit_page_length": {pageSize}}
		request := httptest.NewRequestWithContext(ctx, http.MethodGet, "http://"+site.host+path+"?"+query.Encode(), nil)
		request.Header.Set("Authorization", "Bearer "+buyer)
		recorder := httptest.NewRecorder()
		site.router.ServeHTTP(recorder, request)
		var list struct{ Data []struct{ Title string } }
		if err := json.Unmarshal(recorder.Body.Bytes(), &list); recorder.Code != 200 || err != nil {
			t.Fatalf("list %s: HTTP %d %s (%v)", path, recorder.Code, recorder.Body.String(), err)
		}
		names := []string{}
		for _, row := range list.Data {
			names = append(names, row.Title)
		}
		sort.Strings(names)
		return names
	}
	// Collect the Company Link suggestions in the specified referring DocType.
	lookup := func(site testSite, source string) []string {
		t.Helper()
		query := url.Values{"doctype": {"Scope Company"}, "reference_doctype": {source}, "link_fieldname": {"company"}, "txt": {"Company "}}
		result := call(site, http.MethodGet, api.LinkSearchPath+"?"+query.Encode(), buyer, "", 200)
		var matches []struct{ Label string }
		if err := json.Unmarshal(result.Message, &matches); err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, match := range matches {
			names = append(names, match.Label)
		}
		sort.Strings(names)
		return names
	}
	// Capture named, list, and Link outcomes under the current User Permission rules.
	observe := func(site testSite) state {
		// Record whether the buyer can open one named resource.
		read := func(path string) int {
			_, status := requestDemo(t, ctx, site.router, http.MethodGet, "http://"+site.host+path, buyer, "")
			return status
		}
		return state{
			Purchase: list(site, purchase, "20"), Other: list(site, other, "20"),
			Company: list(site, company, "20"), PurchaseLink: lookup(site, "Scope Purchase"), OtherLink: lookup(site, "Scope Other"),
			ReadB: read(purchase + "/" + site.orderB), ReadEmpty: read(purchase + "/" + site.blank), ReadCompanyB: read(company + "/" + site.b),
		}
	}
	// Compare a restriction phase with the pinned Frappe capture.
	check := func(label string, site testSite, expected state) {
		t.Helper()
		if got := observe(site); !reflect.DeepEqual(got, expected) {
			t.Fatalf("%s differs from oracle: got %+v, want %+v", label, got, expected)
		}
	}
	// Build the User Permission administration payload for the selected Company.
	rule := func(value, applicable string, allowed bool) string {
		t.Helper()
		payload, err := json.Marshal(map[string]any{"user": demoReader, "allow": "Scope Company", "for_value": value, "applicable_for": applicable, "allowed": allowed})
		if err != nil {
			t.Fatal(err)
		}
		return string(payload)
	}

	// Check the sidecar authorization response under the current restriction.
	checkRealtime := func(path string, want int) {
		t.Helper()
		if bridge == nil {
			return
		}
		request := httptest.NewRequestWithContext(ctx, http.MethodGet, "http://"+site.host+api.RealtimeAuthorizePath+"?"+path, nil)
		request.Header.Set("Authorization", "Bearer "+buyer)
		request.Header.Set("X-Emerald-Realtime-Key", realtimeKey)
		reply := httptest.NewRecorder()
		site.router.ServeHTTP(reply, request)
		if reply.Code != want {
			t.Fatalf("realtime authorization for %s returned %d, want %d", path, reply.Code, want)
		}
	}
	const listRoom = "doctype=Scope+Purchase&list=1"
	check("before", site, oracle.Before)
	checkRealtime(listRoom, 200)
	call(site, http.MethodPut, api.UserPermissionsPath, buyer, rule(site.a, "Scope Purchase", true), 403)
	call(site, http.MethodPut, api.UserPermissionsPath, admin, rule("missing", "Scope Purchase", true), 400)
	call(site, http.MethodPut, api.UserPermissionsPath, admin, rule(site.a, "Scope Purchase", true), 200)
	check("scoped", site, oracle.Scoped)
	checkRealtime(listRoom, 403)
	checkRealtime("doctype=Scope+Purchase&name="+url.QueryEscape(site.orderA), 200)
	checkRealtime("doctype=Scope+Purchase&name="+url.QueryEscape(site.orderB), 403)
	if got := list(site, purchase, "2"); !reflect.DeepEqual(got, oracle.Scoped.Purchase) {
		t.Fatalf("restriction was not applied before pagination: %v", got)
	}
	check("site isolation", siteB, oracle.Before)

	original := call(site, http.MethodGet, purchase+"/"+site.orderA, buyer, "", 200)
	call(site, http.MethodPost, purchase, buyer, `{"title":"Denied","company":"company-b"}`, oracle.CreateDenied)
	call(site, http.MethodPut, purchase+"/"+site.orderA, buyer, `{"title":"Denied","company":"company-b"}`, oracle.UpdateDenied)
	call(site, http.MethodDelete, purchase+"/"+site.orderB, buyer, "", oracle.DeleteDenied)
	after := call(site, http.MethodGet, purchase+"/"+site.orderA, buyer, "", 200)
	if unchanged := reflect.DeepEqual(after.Data, original.Data); unchanged != oracle.Unchanged {
		t.Fatalf("rejected update changed the saved record: %+v", after)
	}
	check("after rejected writes", site, oracle.Scoped)
	call(site, http.MethodPut, api.UserPermissionsPath, admin, rule(site.a, "Scope Purchase", false), 200)
	call(site, http.MethodPut, api.UserPermissionsPath, admin, rule(site.a, "", true), 200)
	check("global", site, oracle.Global)
	call(site, http.MethodPut, api.UserPermissionsPath, admin, rule(site.a, "", false), 200)
	check("removed", site, oracle.Removed)
	checkRealtime(listRoom, 200)
}
