package web_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"emerald/internal/document"
	"emerald/internal/web"
)

// TestResourceUpdateOracle replays draft edits, stale timestamps, and permission failures against the oracle.
func TestResourceUpdateOracle(t *testing.T) {
	dsn, capture := os.Getenv("EMERALD_M3_TEST_DSN"), os.Getenv("EMERALD_UPDATE_ORACLE")
	if dsn == "" || capture == "" {
		t.Skip("set a disposable PostgreSQL DSN and the pinned update capture")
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
  name text PRIMARY KEY, owner text, title text, secret text, docstatus smallint DEFAULT 0,
  modified timestamp NOT NULL DEFAULT '2026-01-01', modified_by text
);
INSERT INTO "tabDocType" ("name","source_json") VALUES
  ('Project','{"autoname":"hash","fields":[{"fieldname":"title","reqd":1}]}');
INSERT INTO "tabDocField" ("parent","idx","fieldname","fieldtype","permlevel") VALUES
  ('Project',1,'title','Data',0),('Project',2,'secret','Data',1);
INSERT INTO "tabProject" (name,owner,title,secret) VALUES
  ('Alpha','owner','Alpha','Private Alpha'),('Bravo','other','Bravo','Private Bravo');`)
	if err != nil {
		t.Fatal(err)
	}
	server, err := web.NewServer(map[string]web.Site{
		siteA: {
			Database: db,
			ReadPolicy: func(context.Context, *sql.Tx, string, string, document.Document) (document.ReadAccess, error) {
				return document.ReadAccess{Allowed: true, PermLevels: []int{1}}, nil
			},
			UpdatePolicy: func(_ context.Context, _ *sql.Tx, _, actor string, doc document.Document) (document.UpdateAccess, error) {
				return document.UpdateAccess{Allowed: doc["owner"] == actor}, nil
			},
		},
	}, func(*http.Request, string) (string, error) { return "owner", nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ caseName, name, payload string }{
		{"updated", "Alpha", `{"title":"Revised","secret":"Attempt","modified":"2026-01-01T00:00:00Z"}`},
		{"denied", "Bravo", `{"title":"Denied"}`},
		{"stale", "Alpha", `{"title":"Stale","modified":"2026-01-01T00:00:00Z"}`},
	} {
		r := httptest.NewRequest(http.MethodPut, "http://"+siteA+"/api/resource/Project/"+tc.name, strings.NewReader(tc.payload))
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		var reply struct {
			Data      document.Document
			Exception string `json:"exc_type"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		got := map[string]any{"status": float64(w.Code)}
		if reply.Exception != "" {
			got["error"] = reply.Exception
		} else {
			got["name"], got["title"], got["secret"] = reply.Data["name"], reply.Data["title"], reply.Data["secret"]
		}
		if !reflect.DeepEqual(got, oracle[tc.caseName]) {
			t.Fatalf("%s: got %v, oracle %v", tc.caseName, got, oracle[tc.caseName])
		}
	}
	read := httptest.NewRecorder()
	server.ServeHTTP(read, httptest.NewRequest(http.MethodGet, "http://"+siteA+"/api/resource/Project/Alpha", nil))
	var reply struct{ Data document.Document }
	if err := json.Unmarshal(read.Body.Bytes(), &reply); err != nil || read.Code != http.StatusOK ||
		reply.Data["title"] != oracle["stored"]["title"] || reply.Data["secret"] != oracle["stored"]["secret"] ||
		reply.Data["modified_by"] != "owner" {
		t.Fatalf("saved record mismatch: HTTP %d %s (%v)", read.Code, read.Body, err)
	}
	var deniedTitle string
	if err := db.QueryRowContext(ctx, `SELECT title FROM "tabProject" WHERE name='Bravo'`).Scan(&deniedTitle); err != nil || deniedTitle != "Bravo" {
		t.Fatalf("denied write affected stored record: %q (%v)", deniedTitle, err)
	}
}
