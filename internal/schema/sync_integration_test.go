package schema_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"

	"emerald/internal/document"
	"emerald/internal/metadata"
	"emerald/internal/schema"
	"emerald/internal/web"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	site    = "demo.test"
	docType = "Demo Task"
	fixture = "testdata/apps/demo/demo/tasks/doctype/demo_task/demo_task.json"
)

// TestSyncDocType exercises initial import, concurrent and repeat sync, and additive schema changes.
func TestSyncDocType(t *testing.T) {
	dsn := os.Getenv("EMERALD_M3_SCHEMA_DSN")
	if dsn == "" {
		t.Skip("set EMERALD_M3_SCHEMA_DSN to a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("open schema fixture database")
	}
	t.Cleanup(func() { _ = db.Close() })
	syncer, err := schema.NewSynchronizer(site, db)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}

	// Competing first imports must both succeed against the same empty site.
	done := make(chan error, 2)
	for range cap(done) {
		go func() { done <- syncer.SyncDocType(ctx, data) }()
	}
	for range cap(done) {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	before := describeColumns(t, ctx, db)
	checkStoredDefinition(t, ctx, db, data)

	// The test writes a row into the generated table. Schema setup above
	// comes entirely from the DocType JSON.
	if _, err := db.ExecContext(ctx, `
INSERT INTO "tabDemo Task" ("name", "title", "owner", "description", "estimate")
VALUES ($1, $2, $3, $4, $5)`, "demo-1", "Keep this record", "reader@example.test",
		"Restricted", "900719925474.123456789"); err != nil {
		t.Fatal(err)
	}
	if err := syncer.SyncDocType(ctx, data); err != nil {
		t.Fatal(err)
	}
	if actual := describeColumns(t, ctx, db); !reflect.DeepEqual(before, actual) {
		t.Fatalf("reimport changed the catalog: %v", actual)
	}

	added := json.RawMessage(`{"fieldname":"due_date","fieldtype":"Date","label":"Due Date"}`)
	updated := withField(t, data, added)
	if err := syncer.SyncDocType(ctx, updated); err != nil {
		t.Fatal(err)
	}
	after := describeColumns(t, ctx, db)
	checkStoredDefinition(t, ctx, db, updated)
	compareSchemaObservation(t, before, after)

	// PostgreSQL cannot store an embedded NUL in DocField options. The
	// import reaches the catalog after issuing ALTER TABLE, exercising rollback.
	bad := withField(t, updated, json.RawMessage(`{"fieldname":"should_rollback","fieldtype":"Data","options":"\u0000"}`))
	if err := syncer.SyncDocType(ctx, bad); err == nil {
		t.Fatal("expected catalog storage to fail")
	}
	if actual := describeColumns(t, ctx, db); !reflect.DeepEqual(after, actual) {
		t.Fatalf("failed sync changed the catalog: %v", actual)
	}
	checkStoredDefinition(t, ctx, db, updated)

	changedType := bytes.Replace(updated, []byte(`"fieldtype":"Data"`), []byte(`"fieldtype":"Int"`), 1)
	if err := syncer.SyncDocType(ctx, changedType); !errors.Is(err, schema.ErrUnsupportedSchema) {
		t.Fatalf("incompatible type change: %v", err)
	}
	checkGeneratedResource(t, ctx, db)
}

// withField returns a fixture definition with one extra raw field.
func withField(t *testing.T, data []byte, field json.RawMessage) []byte {
	t.Helper()
	var definition map[string]json.RawMessage
	if err := json.Unmarshal(data, &definition); err != nil {
		t.Fatal(err)
	}
	var fields []json.RawMessage
	if err := json.Unmarshal(definition["fields"], &fields); err != nil {
		t.Fatal(err)
	}
	definition["fields"], _ = json.Marshal(append(fields, field))
	out, err := json.Marshal(definition)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// checkStoredDefinition compares the registered metadata with the imported source and field order.
func checkStoredDefinition(t *testing.T, ctx context.Context, db *sql.DB, data []byte) {
	t.Helper()
	raw, err := metadata.ParseDocType(data)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := raw.Encode()
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := db.QueryRowContext(ctx, `SELECT "source_json"::text FROM "tabDocType" WHERE "name" = $1`, docType).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != string(expected) {
		t.Fatalf("stored source differs from supplied definition: %s", stored)
	}
}

// describeColumns captures the generated PostgreSQL column signature for comparison.
func describeColumns(t *testing.T, ctx context.Context, db *sql.DB) [][]any {
	t.Helper()
	rows, err := db.QueryContext(ctx, `
SELECT attname, format_type(atttypid, atttypmod), attnotnull, COALESCE(pg_get_expr(adbin, adrelid), '')
FROM pg_attribute LEFT JOIN pg_attrdef ON adrelid = attrelid AND adnum = attnum
WHERE attrelid = to_regclass($1) AND attnum > 0 AND NOT attisdropped ORDER BY attname`, `"tabDemo Task"`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result [][]any
	for rows.Next() {
		var name, sqlType, defaultValue string
		var notNull bool
		if err := rows.Scan(&name, &sqlType, &notNull, &defaultValue); err != nil {
			t.Fatal(err)
		}
		result = append(result, []any{name, sqlType, notNull, defaultValue})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

// compareSchemaObservation compares the before-and-after column signatures with the oracle.
func compareSchemaObservation(t *testing.T, before, after [][]any) {
	t.Helper()
	path := os.Getenv("EMERALD_M3_SCHEMA_OBSERVATIONS")
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Commit    string  `json:"framework_commit"`
		DocType   string  `json:"doctype"`
		Before    [][]any `json:"initial_columns"`
		After     [][]any `json:"updated_columns"`
		Preserved bool    `json:"record_preserved"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Commit != "8b19f8c8e334b48e14ecee7231a1a98774c2ebd5" || saved.DocType != docType || !saved.Preserved {
		t.Fatal("unexpected Frappe schema observation provenance")
	}
	if !reflect.DeepEqual(before, saved.Before) || !reflect.DeepEqual(after, saved.After) {
		t.Fatalf("column signatures differ from pinned Frappe\ninitial: %v\nupdated: %v", before, after)
	}
}

// checkGeneratedResource reads a generated table through the generic resource API.
func checkGeneratedResource(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	const actor = "reader@example.test"
	router, err := web.NewServer(map[string]web.Site{
		site: {Database: db, ReadPolicy: func(_ context.Context, _ *sql.Tx, _, actor string, doc document.Document) (document.ReadAccess, error) {
			return document.ReadAccess{Allowed: doc["owner"] == actor}, nil
		}},
	}, func(*http.Request, string) (string, error) { return actor, nil })
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequestWithContext(ctx, http.MethodGet, "http://"+site+"/api/resource/Demo%20Task/demo-1", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("read %s: HTTP %d: %s", docType, response.Code, response.Body)
	}
	var body struct {
		Data document.Document `json:"data"`
	}
	decoder := json.NewDecoder(response.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&body); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]any{
		"doctype": docType, "name": "demo-1", "title": "Keep this record",
		"completed": json.Number("0"), "estimate": json.Number("900719925474.123456789"),
	} {
		if body.Data[name] != want {
			t.Errorf("resource field %q = %v, want %v", name, body.Data[name], want)
		}
	}
	if _, exposed := body.Data["description"]; exposed {
		t.Fatal("resource exposed the generated restricted field")
	}
	t.Logf("Generated DocType resource: %v", body.Data)
}
