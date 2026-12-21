package web_test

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

	"emerald/internal/document"
	"emerald/internal/web"
)

// TestResourceListOracle compares list pagination and field visibility with Frappe.
func TestResourceListOracle(t *testing.T) {
	dsn, capture := os.Getenv("EMERALD_M3_TEST_DSN"), os.Getenv("EMERALD_LIST_ORACLE")
	if dsn == "" || capture == "" {
		t.Skip("set the disposable PostgreSQL DSN and native list capture")
	}
	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var oracle map[string][]document.Document
	if err := json.Unmarshal(data, &oracle); err != nil || len(oracle) != 4 {
		t.Fatalf("invalid oracle capture: %v", err)
	}
	ctx := context.Background()
	db, _ := seedSite(t, ctx, dsn, siteA, "owner", "Open")
	_, err = db.ExecContext(ctx, `
CREATE TEMP TABLE "tabProject" (name text PRIMARY KEY, owner text, title text, secret text);
INSERT INTO "tabDocType" ("name") VALUES ('Project');
INSERT INTO "tabDocField" ("parent","idx","fieldname","fieldtype","permlevel") VALUES
  ('Project',1,'title','Data',0),('Project',2,'secret','Data',1);
INSERT INTO "tabProject" VALUES
  ('Alpha','owner','Alpha','Private Alpha'),
  ('Bravo','admin','Bravo','Private Bravo'),
  ('Charlie','owner','Charlie','Private Charlie');`)
	if err != nil {
		t.Fatal(err)
	}
	server, err := web.NewServer(map[string]web.Site{
		siteA: {
			Database: db,
			ReadPolicy: func(context.Context, *sql.Tx, string, string, document.Document) (document.ReadAccess, error) {
				return document.ReadAccess{}, nil
			},
			ListPolicy: func(_ context.Context, _ *sql.Tx, _, actor, _ string) (document.ListAccess, error) {
				switch actor {
				case "owner":
					return document.ListAccess{Allowed: true, OwnerOnly: true}, nil
				case "admin":
					return document.ListAccess{Allowed: true, PermLevels: []int{1}}, nil
				default:
					return document.ListAccess{}, nil
				}
			},
		},
	}, func(r *http.Request, _ string) (string, error) {
		return r.Header.Get("Authorization"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{"owner", "admin", "denied"} {
		for _, start := range []string{"0", "1"} {
			query := url.Values{"fields": {`["name","title","secret"]`}, "order_by": {"name asc"}, "limit_page_length": {"1"}, "limit_start": {start}}
			r := httptest.NewRequest(http.MethodGet, "http://"+siteA+"/api/resource/Project?"+query.Encode(), nil)
			r.Header.Set("Authorization", actor)
			w := httptest.NewRecorder()
			server.ServeHTTP(w, r)
			if actor == "denied" {
				if w.Code != http.StatusForbidden {
					t.Fatalf("denied query returned HTTP %d", w.Code)
				}
				continue
			}
			var got struct {
				Data []document.Document
			}
			want, ok := oracle[actor+"_"+start]
			if !ok || w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || !reflect.DeepEqual(got.Data, want) {
				t.Fatalf("%s at offset %s: got HTTP %d %s, oracle %v", actor, start, w.Code, w.Body, want)
			}
		}
	}
}
