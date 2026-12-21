package web_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"emerald/internal/document"
	"emerald/internal/web"
)

// TestResourceDeleteOracle compares allowed and denied draft deletes with Frappe observations.
func TestResourceDeleteOracle(t *testing.T) {
	dsn, capture := os.Getenv("EMERALD_M3_TEST_DSN"), os.Getenv("EMERALD_DELETE_ORACLE")
	if dsn == "" || capture == "" {
		t.Skip("set a disposable PostgreSQL DSN and the pinned delete capture")
	}
	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var oracle map[string]map[string]any
	if err := json.Unmarshal(data, &oracle); err != nil || len(oracle) != 4 {
		t.Fatalf("invalid oracle capture: %v", err)
	}
	ctx := context.Background()
	db, _ := seedSite(t, ctx, dsn, siteA, "owner", "Open")
	_, err = db.ExecContext(ctx, `
ALTER TABLE "tabDocType" ADD COLUMN source_json json;
CREATE TEMP TABLE "tabProject" (
  name text PRIMARY KEY, owner text, docstatus smallint DEFAULT 0
);
INSERT INTO "tabDocType" ("name","source_json") VALUES ('Project','{"autoname":"hash","fields":[]}');
INSERT INTO "tabProject" VALUES ('Alpha','owner',0),('Bravo','other',0),('Submitted','owner',1),('Linked','owner',0);`)
	if err != nil {
		t.Fatal(err)
	}
	server, err := web.NewServer(map[string]web.Site{
		siteA: {
			Database: db,
			ReadPolicy: func(context.Context, *sql.Tx, string, string, document.Document) (document.ReadAccess, error) {
				return document.ReadAccess{Allowed: true}, nil
			},
			DeletePolicy: func(_ context.Context, _ *sql.Tx, _, actor string, doc document.Document) (bool, error) {
				return doc["owner"] == actor, nil
			},
		},
	}, func(*http.Request, string) (string, error) { return "owner", nil })
	if err != nil {
		t.Fatal(err)
	}
	// Send a DELETE request for the named fixture through the Gin server.
	remove := func(name string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodDelete, "http://"+siteA+"/api/resource/Project/"+name, nil)
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		return w
	}
	for _, tc := range []struct{ caseName, name string }{
		{"denied", "Bravo"}, {"deleted", "Alpha"}, {"missing", "Alpha"},
	} {
		w := remove(tc.name)
		var reply struct {
			Data      string
			Exception string `json:"exc_type"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		got := map[string]any{"status": float64(w.Code)}
		if reply.Exception != "" {
			got["error"] = reply.Exception
		} else {
			got["data"] = reply.Data
		}
		if !reflect.DeepEqual(got, oracle[tc.caseName]) {
			t.Fatalf("%s: got %v, oracle %v", tc.caseName, got, oracle[tc.caseName])
		}
	}
	if w := remove("Submitted"); w.Code != http.StatusNotImplemented {
		t.Fatalf("submitted record returned HTTP %d", w.Code)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO "tabDocField" ("parent","fieldtype","options") VALUES ('ToDo','Link','Project')`); err != nil {
		t.Fatal(err)
	}
	if w := remove("Linked"); w.Code != http.StatusNotImplemented {
		t.Fatalf("potentially linked record returned HTTP %d", w.Code)
	}
	for label, name := range map[string]string{"deleted": "Alpha", "denied": "Bravo", "submitted": "Submitted", "linked": "Linked"} {
		var exists bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM "tabProject" WHERE name = $1)`, name).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		want := label == "submitted" || label == "linked" || oracle["stored"][label] == true
		if exists != want {
			t.Fatalf("stored %s record exists = %t, want %t", label, exists, want)
		}
	}
}
