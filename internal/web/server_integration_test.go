package web_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"emerald/internal/api"
	"emerald/internal/document"
	"emerald/internal/web"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	siteA    = "reference-a.test"
	siteB    = "reference-b.test"
	shared   = "TODO-M3-READ-INTEGRATION"
	resource = "/api/resource/ToDo/"
)

// TestServerResourceRead uses two disposable PostgreSQL databases. The
// authenticator below is a fixture keyed by site and test credential.
func TestServerResourceRead(t *testing.T) {
	dsnA, dsnB := os.Getenv("EMERALD_M3_TEST_DSN"), os.Getenv("EMERALD_M3_SITE_B_DSN")
	if dsnA == "" || dsnB == "" {
		t.Skip("set EMERALD_M3_TEST_DSN and EMERALD_M3_SITE_B_DSN for two-site integration checks")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	dbA, nameA := seedSite(t, ctx, dsnA, siteA, "reader-a@example.test", "Open")
	dbB, nameB := seedSite(t, ctx, dsnB, siteB, "reader-b@example.test", "Closed")
	if nameA == nameB {
		t.Fatalf("two-site test requires distinct PostgreSQL databases, both were %q", nameA)
	}
	// Apply the assigned-user Read rule for the site isolation fixture.
	policy := func(_ context.Context, _ *sql.Tx, _, actor string, doc document.Document) (document.ReadAccess, error) {
		return document.ReadAccess{Allowed: doc["allocated_to"] == actor}, nil
	}
	actors := map[string]map[string]string{
		siteA: {"Bearer site-a": "reader-a@example.test", "Bearer unrelated": "unrelated@example.test"},
		siteB: {"Bearer site-b": "reader-b@example.test"},
	}
	router, err := web.NewServer(map[string]web.Site{
		siteA: {Database: dbA, ReadPolicy: policy},
		siteB: {Database: dbB, ReadPolicy: policy},
	}, func(r *http.Request, site string) (string, error) {
		actor, ok := actors[site][r.Header.Get("Authorization")]
		if !ok {
			return "", api.ErrUnauthenticated
		}
		return actor, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	native := readFrappeObservations(t)
	for _, tc := range []struct {
		name, host, path, credential string
		status                       int
		exception, site, comparison  string
	}{
		{"site A", siteA, shared, "Bearer site-a", http.StatusOK, "", siteA, "assigned user"},
		{"site B", siteB, shared, "Bearer site-b", http.StatusOK, "", siteB, ""},
		{"normalized host", "REFERENCE-A.TEST:8080", shared + "/", "Bearer site-a", http.StatusOK, "", siteA, ""},
		{"unknown host", "unknown.test", shared, "Bearer site-b", http.StatusNotFound, "DoesNotExistError", "", ""},
		{"site A credential on B", siteB, shared, "Bearer site-a", http.StatusUnauthorized, "AuthenticationError", "", ""},
		{"denied record", siteA, shared, "Bearer unrelated", http.StatusForbidden, "PermissionError", "", "unrelated user"},
		{"missing record", siteA, "TODO-M3-MISSING", "Bearer site-a", http.StatusNotFound, "DoesNotExistError", "", "missing record"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(ctx, http.MethodGet, "http://"+tc.host+resource+tc.path, nil)
			request.Header.Set("Authorization", tc.credential)
			request.Header.Set("X-Forwarded-Host", siteB)
			request.Header.Set("X-Frappe-Site-Name", siteB)
			request.Header.Set("X-Frappe-User", "reader-b@example.test")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			var body struct {
				Data      document.Document `json:"data"`
				Exception string            `json:"exc_type"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode HTTP %d: %v", response.Code, err)
			}
			if response.Code != tc.status || body.Exception != tc.exception {
				t.Fatalf("got HTTP %d %q, want %d %q", response.Code, body.Exception, tc.status, tc.exception)
			}
			if tc.site != "" {
				if body.Data["name"] != shared || body.Data["description"] != tc.site {
					t.Fatalf("unexpected document for %s: %v", tc.site, body.Data)
				}
			} else if body.Data != nil {
				t.Fatal("error response contains document data")
			}
			if native != nil && tc.comparison != "" {
				observed := native[tc.comparison]
				if response.Code != observed.Status || body.Exception != observed.Exception {
					t.Fatalf("HTTP %d %q differs from pinned Frappe %d %q", response.Code, body.Exception, observed.Status, observed.Exception)
				}
				if tc.status == http.StatusOK && (body.Data["status"] != observed.StatusField || body.Data["priority"] != observed.Priority) {
					t.Fatalf("document status or priority differs from pinned Frappe: %v", body.Data)
				}
			}
		})
	}
}

// seedSite creates a minimal ToDo fixture whose values distinguish one site's responses from another.
func seedSite(t *testing.T, ctx context.Context, dsn, site, actor, status string) (*sql.DB, string) {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("open PostgreSQL test database")
	}
	t.Cleanup(func() { _ = db.Close() })
	// Session-local tables keep the fixture scoped to this connection.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	var name string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name); err != nil {
		t.Fatal("read PostgreSQL test database identity")
	}
	if _, err := db.ExecContext(ctx, `
CREATE TEMP TABLE "tabDocType" ("name" text PRIMARY KEY, "istable" integer, "is_virtual" integer, "issingle" integer);
CREATE TEMP TABLE "tabDocField" (
	"parent" text, "parenttype" text DEFAULT 'DocType', "parentfield" text DEFAULT 'fields',
	"idx" integer, "fieldname" text, "fieldtype" text, "options" text, "permlevel" integer,
	"is_virtual" integer, "mask" integer
);
CREATE TEMP TABLE "tabToDo" (
	"name" text PRIMARY KEY, "description" text, "allocated_to" text, "status" text, "priority" text
);
INSERT INTO "tabDocType" ("name") VALUES ('ToDo');
INSERT INTO "tabDocField" ("parent", "idx", "fieldname", "fieldtype") VALUES
	('ToDo', 1, 'description', 'Text'), ('ToDo', 2, 'allocated_to', 'Link'),
	('ToDo', 3, 'status', 'Select'), ('ToDo', 4, 'priority', 'Select')`); err != nil {
		t.Fatalf("create PostgreSQL fixtures for %s: %v", site, err)
	}
	if _, err := db.ExecContext(ctx, `
INSERT INTO "tabToDo" ("name", "description", "allocated_to", "status", "priority")
VALUES ($1, $2, $3, $4, 'Medium')`, shared, site, actor, status); err != nil {
		t.Fatalf("seed PostgreSQL fixtures for %s: %v", site, err)
	}
	return db, name
}

type frappeObservation struct {
	Case        string `json:"case"`
	Status      int    `json:"status"`
	Exception   string `json:"exc_type"`
	StatusField string `json:"status_field"`
	Priority    string `json:"priority"`
}

// readFrappeObservations loads named-resource outcomes after checking the capture's provenance.
func readFrappeObservations(t *testing.T) map[string]frappeObservation {
	t.Helper()
	path := os.Getenv("EMERALD_M3_FRAPPE_OBSERVATIONS")
	if path == "" {
		return nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Commit       string              `json:"framework_commit"`
		Endpoint     string              `json:"endpoint"`
		Observations []frappeObservation `json:"observations"`
	}
	if err := json.Unmarshal(content, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Commit != "8b19f8c8e334b48e14ecee7231a1a98774c2ebd5" || saved.Endpoint != "GET /api/resource/ToDo/<name>" {
		t.Fatal("unexpected Frappe observations provenance")
	}
	byCase := make(map[string]frappeObservation, len(saved.Observations))
	for _, observation := range saved.Observations {
		byCase[observation.Case] = observation
	}
	return byCase
}
