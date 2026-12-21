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
)

// TestDeskOrderAndFormBundleOracle compares configured list order and repeated child metadata with Frappe.
func TestDeskOrderAndFormBundleOracle(t *testing.T) {
	dsn, capture := os.Getenv("EMERALD_M3_DEMO_DSN"), os.Getenv("EMERALD_DESK_ORDER_ORACLE")
	if dsn == "" || capture == "" {
		t.Skip("set the disposable demo DSN and native Desk ordering capture")
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		First, Second, Explicit, Bundle []string
		SortField                       string `json:"sort_field"`
		SortOrder                       string `json:"sort_order"`
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const token = "desk-order-oracle"
	child := []byte(`{"doctype":"DocType","name":"Ordering Row","istable":1,"fields":[{"fieldname":"value","fieldtype":"Data"}]}`)
	parent := []byte(`{"doctype":"DocType","name":"Ordering Parent","sort_field":"title","sort_order":"ASC","fields":[
		{"fieldname":"title","fieldtype":"Data"},
		{"fieldname":"secret","fieldtype":"Data","permlevel":1},
		{"fieldname":"first","fieldtype":"Table","options":"Ordering Row"},
		{"fieldname":"second","fieldtype":"Table","options":"Ordering Row"}
	]}`)
	router, err := newDemo(ctx, db, "127.0.0.1", token, nil, child, parent)
	if err != nil {
		t.Fatal(err)
	}
	const resource = "http://127.0.0.1/api/resource/Ordering%20Parent"
	for _, input := range []string{`{"title":"Bravo"}`, `{"title":"Charlie"}`, `{"title":"Alpha"}`} {
		reply, status := requestDemo(t, ctx, router, http.MethodPost, resource, token, input)
		if status != 200 {
			t.Fatalf("create HTTP %d %+v", status, reply)
		}
	}
	// The fixture owner has no level-one Write grant, so seed this field
	// directly to check whether its values influence the public ordering.
	if _, err := db.ExecContext(ctx, `
		UPDATE "tabOrdering Parent"
		SET secret = CASE title WHEN 'Bravo' THEN 'a' WHEN 'Charlie' THEN 'b' ELSE 'c' END
	`); err != nil {
		t.Fatal(err)
	}

	// Read the list or form response as the authenticated fixture actor.
	get := func(path string, dest any) {
		t.Helper()
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if err := json.Unmarshal(w.Body.Bytes(), dest); err != nil || w.Code != 200 {
			t.Fatalf("GET %s HTTP %d: %s (%v)", path, w.Code, w.Body, err)
		}
	}
	var form struct {
		Docs []struct {
			Name      string
			SortField string `json:"sort_field"`
			SortOrder string `json:"sort_order"`
		}
	}
	get("http://127.0.0.1"+api.FormMetadataPath+"?doctype=Ordering+Parent", &form)
	var bundle []string
	for _, doc := range form.Docs {
		switch doc.Name {
		case "Ordering Parent":
			bundle = append(bundle, "parent")
		case "Ordering Row":
			bundle = append(bundle, "child")
		default:
			t.Fatalf("unexpected bundle DocType %q", doc.Name)
		}
	}
	if !reflect.DeepEqual(bundle, oracle.Bundle) ||
		form.Docs[0].SortField != oracle.SortField || strings.ToLower(form.Docs[0].SortOrder) != oracle.SortOrder {
		t.Fatalf("bundle or sort metadata differs: %+v", form)
	}
	configuredOrder := form.Docs[0].SortField + " " + form.Docs[0].SortOrder
	for _, tc := range []struct {
		order, start string
		want         []string
	}{
		{configuredOrder, "0", oracle.First},
		{configuredOrder, "1", oracle.Second},
		{"title desc", "0", oracle.Explicit},
		{"secret asc", "0", []string{"Alpha"}},
	} {
		query := url.Values{"order_by": {tc.order}, "limit_start": {tc.start}, "limit_page_length": {"1"}, "fields": {`["title","secret"]`}}
		var page struct{ Data []map[string]any }
		get(resource+"?"+query.Encode(), &page)
		var titles []string
		for _, row := range page.Data {
			if _, visible := row["secret"]; visible {
				t.Fatal("list exposed a protected field")
			}
			titles = append(titles, row["title"].(string))
		}
		if !reflect.DeepEqual(titles, tc.want) {
			t.Fatalf("%q at %s: got %v, want %v", tc.order, tc.start, titles, tc.want)
		}
	}
}
