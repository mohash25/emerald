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

// TestChildLinksOracle replays child-row Link lookup, write validation, and site isolation against Frappe observations.
func TestChildLinksOracle(t *testing.T) {
	dsn, otherDSN, capture := os.Getenv("EMERALD_CHILD_LINK_DSN"), os.Getenv("EMERALD_CHILD_LINK_SITE_B_DSN"), os.Getenv("EMERALD_CHILD_LINK_ORACLE")
	if dsn == "" || otherDSN == "" || capture == "" {
		t.Skip("set both disposable site DSNs and a child Link oracle capture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	type rejection struct {
		Status int
		Error  string
	}
	var oracle struct {
		ChildField struct {
			Type          string
			TargetMatches bool `json:"target_matches"`
		} `json:"child_field"`
		Lookup []struct {
			Label             string
			DescriptionIsName bool `json:"description_is_name"`
		}
		InvalidCreate      rejection `json:"invalid_create"`
		InvalidUpdate      rejection `json:"invalid_update"`
		ValidAndEmpty      bool      `json:"valid_and_empty"`
		Unchanged          bool
		ClearedAndRelinked bool `json:"cleared_and_relinked"`
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}

	const token = "child-link-oracle"
	const base = "/api/resource/"
	const site = "http://127.0.0.1"
	const otherSite = "http://child-links.test"
	// Install the same parent and child fixtures in an independent site database.
	openSite := func(dsn, host string) (*sql.DB, http.Handler) {
		t.Helper()
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		router, err := newDemo(ctx, db, host, token, nil, []byte(`{"doctype":"DocType","name":"Child Link Seed","fields":[]}`))
		if err != nil {
			t.Fatal(err)
		}
		return db, router
	}
	// Create a fixture through the document API and require a successful response.
	post := func(router http.Handler, address, data string) demoReply {
		t.Helper()
		reply, status := requestDemo(t, ctx, router, http.MethodPost, address, token, data)
		if status != http.StatusOK {
			t.Fatalf("POST %s: HTTP %d %+v", address, status, reply)
		}
		return reply
	}
	db, router := openSite(dsn, "127.0.0.1")
	_, other := openSite(otherDSN, "child-links.test")
	const itemType = `{"name":"Child Link Item","module":"Emerald Reference","title_field":"title","show_title_field_in_link":1,"fields":[{"fieldname":"title","fieldtype":"Data","label":"Title"}]}`
	item := post(router, site+base+"DocType", itemType)
	post(other, otherSite+base+"DocType", itemType)
	child := post(router, site+base+"DocType", `{"name":"Child Link Line","module":"Emerald Reference","istable":1,"fields":[{"fieldname":"item","fieldtype":"Link","label":"Item","options":"Child Link Item"},{"fieldname":"quantity","fieldtype":"Int","label":"Quantity"}]}`)
	field := child.Data["fields"].([]any)[0].(map[string]any)
	if field["fieldtype"] != oracle.ChildField.Type || (field["options"] == item.Data["name"]) != oracle.ChildField.TargetMatches {
		t.Fatalf("child Link definition differs from oracle: %+v", field)
	}
	post(router, site+base+"DocType", `{"name":"Child Link Order","module":"Emerald Reference","fields":[{"fieldname":"title","fieldtype":"Data","label":"Title"},{"fieldname":"lines","fieldtype":"Table","label":"Lines","options":"Child Link Line"}]}`)
	const itemPath = base + "Child%20Link%20Item"
	owned := post(router, site+itemPath, `{"title":"Paper White"}`).Data["name"].(string)
	denied := post(router, site+itemPath, `{"title":"Paper Blue"}`).Data["name"].(string)
	foreign := post(other, otherSite+itemPath, `{"title":"Paper Grey"}`).Data["name"].(string)
	if _, err := db.ExecContext(ctx, `UPDATE "tabChild Link Item" SET owner = $1 WHERE name = $2`, "other@example.test", denied); err != nil {
		t.Fatal(err)
	}

	query := url.Values{"reference_doctype": {"Child Link Line"}, "link_fieldname": {"item"}, "doctype": {"Child Link Item"}, "txt": {"aper"}}
	search, status := requestDemo(t, ctx, router, http.MethodGet, site+"/api/method/frappe.desk.search.search_link?"+query.Encode(), token, "")
	var matches []struct{ Value, Label, Description string }
	if status != http.StatusOK {
		t.Fatalf("search from child form: HTTP %d %+v", status, search)
	}
	if err := json.Unmarshal(search.Message, &matches); err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || len(oracle.Lookup) != 1 || matches[0].Value != owned || matches[0].Label != oracle.Lookup[0].Label ||
		(matches[0].Description == owned) != oracle.Lookup[0].DescriptionIsName {
		t.Fatalf("child Link search differs from oracle: %+v", matches)
	}

	const order = site + base + "Child%20Link%20Order"
	invalid, status := requestDemo(t, ctx, router, http.MethodPost, order, token, `{"title":"Invalid","lines":[{"item":"`+owned+`"},{"item":"`+foreign+`"}]}`)
	if status != oracle.InvalidCreate.Status || invalid.ErrorType != oracle.InvalidCreate.Error {
		t.Fatalf("invalid child Link create returned HTTP %d %+v", status, invalid)
	}
	for _, query := range []string{`SELECT count(*) FROM "tabChild Link Order"`, `SELECT count(*) FROM "tabChild Link Line"`} {
		var count int
		if err := db.QueryRowContext(ctx, query).Scan(&count); err != nil || count != 0 {
			t.Fatalf("failed create left records: %d (%v)", count, err)
		}
	}

	// Extract the saved child collection for Link value comparisons.
	rows := func(reply demoReply) []map[string]any {
		t.Helper()
		items, ok := reply.Data["lines"].([]any)
		if !ok || len(items) != 2 {
			t.Fatalf("expected two child rows: %+v", reply)
		}
		return []map[string]any{items[0].(map[string]any), items[1].(map[string]any)}
	}
	created := post(router, order, `{"title":"Original","lines":[{"item":"`+owned+`","quantity":2},{"item":"","quantity":1}]}`)
	lines := rows(created)
	if (lines[0]["item"] == owned && lines[1]["item"] == "") != oracle.ValidAndEmpty {
		t.Fatalf("valid and empty child Links differ from oracle: %+v", lines)
	}
	address := order + "/" + created.Data["name"].(string)
	first, second := lines[0]["name"].(string), lines[1]["name"].(string)
	invalid, status = requestDemo(t, ctx, router, http.MethodPut, address, token,
		`{"title":"Invalid","lines":[{"name":"`+first+`","quantity":7},{"name":"`+second+`","item":"missing"}]}`)
	if status != oracle.InvalidUpdate.Status || invalid.ErrorType != oracle.InvalidUpdate.Error {
		t.Fatalf("invalid child Link update returned HTTP %d %+v", status, invalid)
	}
	stored, status := requestDemo(t, ctx, router, http.MethodGet, address, token, "")
	if status != http.StatusOK {
		t.Fatalf("read after rejected update returned HTTP %d %+v", status, stored)
	}
	lines = rows(stored)
	unchanged := stored.Data["title"] == "Original" && lines[0]["quantity"] == json.Number("2") && lines[1]["item"] == ""
	if unchanged != oracle.Unchanged || stored.Data["modified"] != created.Data["modified"] {
		t.Fatalf("rejected update changed the saved order or rows: %+v", stored)
	}
	updated, status := requestDemo(t, ctx, router, http.MethodPut, address, token,
		`{"lines":[{"name":"`+first+`","item":""},{"name":"`+second+`","item":"`+owned+`","quantity":3}]}`)
	if status != http.StatusOK {
		t.Fatalf("clear and relink returned HTTP %d %+v", status, updated)
	}
	lines = rows(updated)
	if (lines[0]["item"] == "" && lines[1]["item"] == owned && lines[1]["name"] == second) != oracle.ClearedAndRelinked {
		t.Fatalf("clear and relink differs from oracle: %+v", lines)
	}
}
