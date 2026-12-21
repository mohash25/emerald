package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"
)

// TestStaticLinksOracle replays static Link lookup, validation, and cross-site behavior.
func TestStaticLinksOracle(t *testing.T) {
	dsn, otherDSN, capture := os.Getenv("EMERALD_M3_DEMO_DSN"), os.Getenv("EMERALD_M3_SITE_B_DSN"), os.Getenv("EMERALD_LINK_ORACLE")
	if dsn == "" || otherDSN == "" || capture == "" {
		t.Skip("set disposable demo and second-site DSNs and a Link oracle capture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Lookup []struct {
			Label             string
			DescriptionIsName bool `json:"description_is_name"`
		}
		EmptyLookupCount   int `json:"empty_lookup_count"`
		LiteralLookupCount int `json:"literal_lookup_count"`
		InvalidCreate      struct {
			Status int
			Error  string
		} `json:"invalid_create"`
		InvalidUpdate struct {
			Status int
			Error  string
		} `json:"invalid_update"`
		OptionalEmpty bool `json:"optional_empty"`
		Linked        bool
		Unchanged     bool
		Cleared       bool
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}

	const token = "static-link-oracle"
	const supplier = "/api/resource/Oracle%20Supplier"
	const request = "/api/resource/Oracle%20Purchase"
	// Install the Link target and referring DocType on one site.
	openSite := func(dsn, host string) (*sql.DB, http.Handler) {
		t.Helper()
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		root := "http://" + host
		router, err := newDemo(ctx, db, host, token, nil, []byte(`{"doctype":"DocType","name":"Link Test Seed","fields":[]}`))
		if err != nil {
			t.Fatal(err)
		}
		for _, definition := range []string{
			`{"name":"Oracle Supplier","module":"Emerald Reference","title_field":"title","show_title_field_in_link":1,"fields":[{"fieldname":"title","fieldtype":"Data","label":"Title"}]}`,
			`{"name":"Oracle Purchase","module":"Emerald Reference","fields":[{"fieldname":"supplier","fieldtype":"Link","label":"Supplier","options":"Oracle Supplier"}]}`,
		} {
			reply, status := requestDemo(t, ctx, router, http.MethodPost, root+"/api/resource/DocType", token, definition)
			if status != http.StatusOK {
				t.Fatalf("author DocType on %s: HTTP %d %+v", host, status, reply)
			}
		}
		return db, router
	}
	const site = "http://127.0.0.1"
	const otherSite = "http://second.test"
	db, router := openSite(dsn, "127.0.0.1")
	_, other := openSite(otherDSN, "second.test")

	// Create the fixture records using the ordinary resource path.
	post := func(handler http.Handler, path, body string) demoReply {
		t.Helper()
		result, status := requestDemo(t, ctx, handler, http.MethodPost, path, token, body)
		if status != http.StatusOK {
			t.Fatalf("POST %s: HTTP %d %+v", path, status, result)
		}
		return result
	}
	owned := post(router, site+supplier, `{"title":"Acme North"}`).Data["name"].(string)
	denied := post(router, site+supplier, `{"title":"Acme South"}`).Data["name"].(string)
	foreign := post(other, otherSite+supplier, `{"title":"Acme East"}`).Data["name"].(string)
	if _, err := db.ExecContext(ctx, `UPDATE "tabOracle Supplier" SET "owner" = $1 WHERE "name" = $2`, "someone-else@example.test", denied); err != nil {
		t.Fatal(err)
	}

	// Request a Link suggestion page for the selected target and search text.
	search := func(text, length, start, target string) ([]struct{ Value, Label, Description string }, int) {
		t.Helper()
		params := url.Values{
			"reference_doctype": {"Oracle Purchase"}, "link_fieldname": {"supplier"},
			"doctype": {target}, "txt": {text}, "page_length": {length}, "start": {start},
		}
		reply, status := requestDemo(t, ctx, router, http.MethodGet, site+"/api/method/frappe.desk.search.search_link?"+params.Encode(), token, "")
		var matches []struct{ Value, Label, Description string }
		if status == http.StatusOK {
			if err := json.Unmarshal(reply.Message, &matches); err != nil {
				t.Fatal(err)
			}
		}
		return matches, status
	}
	rows, status := search("cme", "10", "0", "Oracle Supplier")
	if status != http.StatusOK || len(rows) != 1 || len(oracle.Lookup) != 1 || rows[0].Value != owned ||
		rows[0].Label != oracle.Lookup[0].Label || (rows[0].Description == owned) != oracle.Lookup[0].DescriptionIsName {
		t.Fatalf("lookup differs from oracle: HTTP %d %+v", status, rows)
	}
	for _, tc := range []struct {
		text, start, target string
		count, status       int
	}{
		{"", "0", "Oracle Supplier", oracle.EmptyLookupCount, 200},
		{"Acme North", "0", "Oracle Supplier", oracle.LiteralLookupCount, 200},
		{"", "1", "Oracle Supplier", 0, 200},
		{foreign, "0", "Oracle Supplier", 0, 200},
		{"%", "0", "Oracle Supplier", 0, 200},
		{"", "0", "Oracle Purchase", 0, 400},
	} {
		matches, status := search(tc.text, "1", tc.start, tc.target)
		if status != tc.status || len(matches) != tc.count {
			t.Fatalf("lookup for %q in %s: HTTP %d %+v", tc.text, tc.target, status, matches)
		}
	}

	empty := post(router, site+request, `{"supplier":""}`)
	if (empty.Data["supplier"] == "") != oracle.OptionalEmpty {
		t.Fatalf("optional empty Link differs from oracle: %+v", empty)
	}
	linked := post(router, site+request, `{"supplier":"`+owned+`"}`)
	if (linked.Data["supplier"] == owned) != oracle.Linked {
		t.Fatalf("valid Link differs from oracle: %+v", linked)
	}
	address := site + request + "/" + linked.Data["name"].(string)
	invalid, status := requestDemo(t, ctx, router, http.MethodPost, site+request, token, `{"supplier":"`+foreign+`"}`)
	if status != oracle.InvalidCreate.Status || invalid.ErrorType != oracle.InvalidCreate.Error {
		t.Fatalf("foreign Link returned HTTP %d %+v", status, invalid)
	}
	invalid, status = requestDemo(t, ctx, router, http.MethodPut, address, token, `{"supplier":"missing"}`)
	if status != oracle.InvalidUpdate.Status || invalid.ErrorType != oracle.InvalidUpdate.Error {
		t.Fatalf("invalid Link update returned HTTP %d %+v", status, invalid)
	}
	reopened, status := requestDemo(t, ctx, router, http.MethodGet, address, token, "")
	if status != http.StatusOK || (reopened.Data["supplier"] == owned) != oracle.Unchanged ||
		reopened.Data["modified"] != linked.Data["modified"] {
		t.Fatalf("failed Link update changed the record: HTTP %d %+v", status, reopened)
	}
	cleared, status := requestDemo(t, ctx, router, http.MethodPut, address, token, `{"supplier":""}`)
	if status != http.StatusOK || (cleared.Data["supplier"] == "") != oracle.Cleared {
		t.Fatalf("clear Link returned HTTP %d %+v", status, cleared)
	}
}
