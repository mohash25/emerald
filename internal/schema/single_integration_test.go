package schema_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"emerald/internal/document"
	"emerald/internal/schema"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type rollbackSingleController struct{ name string }

func (controller rollbackSingleController) DocType() string { return controller.name }
func (rollbackSingleController) PrepareSave(context.Context, *sql.Tx, document.Document, []int, map[string]json.RawMessage) (document.SaveHooks, error) {
	return document.SaveHooks{AfterSave: func(document.Document) error { return document.ErrValidation }}, nil
}

// TestSingleDocTypeIntegration exercises shared storage and document reads for Singles.
func TestSingleDocTypeIntegration(t *testing.T) {
	dsn := os.Getenv("EMERALD_M3_SCHEMA_DSN")
	if dsn == "" {
		t.Skip("set EMERALD_M3_SCHEMA_DSN to a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	syncer, err := schema.NewSynchronizer(site, db)
	if err != nil {
		t.Fatal(err)
	}

	name := fmt.Sprintf("Single Fixture %d", time.Now().UnixNano())
	data := singleFixture(name)
	if err := syncer.SyncDocType(ctx, data); err != nil {
		t.Fatal(err)
	}
	var tableExists bool
	if err := db.QueryRowContext(ctx, `
SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = current_schema() AND tablename = $1)`, "tab"+name).Scan(&tableExists); err != nil {
		t.Fatal(err)
	}
	if tableExists {
		t.Fatal("Single sync created a per-type table")
	}
	var single, child bool
	if err := db.QueryRowContext(ctx, `SELECT "issingle" <> 0, "istable" <> 0 FROM "tabDocType" WHERE "name" = $1`, name).Scan(&single, &child); err != nil {
		t.Fatal(err)
	}
	if !single || child {
		t.Fatalf("stored flags: single=%v child=%v", single, child)
	}
	checkSingleRows(t, ctx, db, name)
	checkSingleReader(t, ctx, db, name)

	if _, err := db.ExecContext(ctx, `UPDATE "tabSingles" SET "value" = 'Saved title' WHERE "doctype" = $1 AND "field" = 'title'`, name); err != nil {
		t.Fatal(err)
	}
	if err := syncer.SyncDocType(ctx, data); err != nil {
		t.Fatal(err)
	}
	var title string
	if err := db.QueryRowContext(ctx, `SELECT "value" FROM "tabSingles" WHERE "doctype" = $1 AND "field" = 'title'`, name).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "Saved title" {
		t.Fatalf("repeat sync overwrote saved value: %q", title)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	locked, err := document.GetDocInTransaction(ctx, tx, name, "alias", true)
	if err != nil {
		t.Fatal(err)
	}
	if locked["name"] != name || locked["title"] != "Saved title" {
		t.Fatalf("locked Single read: %#v", locked)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	reader, err := document.NewReader(site, db, allowPolicy, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM "tabSingles" WHERE "doctype" = $1`, name); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO "tabSingles" ("doctype", "field", "value") VALUES ($1, 'title', 'Partial')`, name); err != nil {
		t.Fatal(err)
	}
	partial, err := reader.GetDoc(ctx, name, "partial-alias")
	if err != nil || partial["name"] != "partial-alias" || partial["title"] != "Partial" {
		t.Fatalf("partial Single row and alias: %#v, %v", partial, err)
	}
	if partial["unchecked"] != int64(0) || partial["absent_int"] != nil {
		t.Fatalf("partial Single numeric fields: unchecked=%#v absent_int=%#v", partial["unchecked"], partial["absent_int"])
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM "tabSingles" WHERE "doctype" = $1`, name); err != nil {
		t.Fatal(err)
	}
	fallback, err := reader.GetDoc(ctx, name, "other")
	if err != nil {
		t.Fatal(err)
	}
	if fallback["name"] != name || fallback["title"] != "Default title" || fallback["enabled"] != int64(1) ||
		fallback["limit"] != int64(5) || fallback["mode"] != "One" || fallback["duration"] != "1200" {
		t.Fatalf("Single fallback defaults: %#v", fallback)
	}
	if fallback["absent_int"] != nil {
		t.Fatalf("absent Int fallback: %#v", fallback["absent_int"])
	}
	if fallback["name"] != name {
		t.Fatalf("empty Single uses canonical name: %#v", fallback["name"])
	}
	if amount, ok := fallback["amount"].(json.Number); !ok || amount != "12.5" {
		t.Fatalf("Currency fallback: %#v", fallback["amount"])
	}

	second := fmt.Sprintf("Second Single %d", time.Now().UnixNano())
	if err := syncer.SyncDocType(ctx, singleDataFixture(second, "Second default")); err != nil {
		t.Fatal(err)
	}
	secondDoc, err := reader.GetDoc(ctx, second, second)
	if err != nil {
		t.Fatal(err)
	}
	if secondDoc["title"] != "Second default" {
		t.Fatalf("second Single: %#v", secondDoc)
	}

	if err := syncer.SyncDocType(ctx, singleFixtureWithSingleFlag(t, data, 0)); !errors.Is(err, schema.ErrUnsupportedSchema) {
		t.Fatalf("Single to regular change: %v", err)
	}
	if err := syncer.SyncDocType(ctx, tableFieldSingleFixture(name+" Bad")); !errors.Is(err, schema.ErrUnsupportedSchema) {
		t.Fatalf("Single with table field: %v", err)
	}
	if err := syncer.SyncDocType(ctx, []byte(`{"doctype":"DocType","name":"Singles","fields":[]}`)); !errors.Is(err, schema.ErrUnsupportedSchema) {
		t.Fatalf("regular DocType collides with shared Singles storage: %v", err)
	}

}

// singleFixture returns the integration DocType with varied Single field types.
func singleFixture(name string) []byte {
	return []byte(fmt.Sprintf(`{
 "doctype": "DocType", "name": %q, "module": "Emerald Reference", "issingle": 1,
 "fields": [
  {"fieldname": "section", "fieldtype": "Section Break"},
  {"fieldname": "title", "fieldtype": "Data", "default": "Default title"},
  {"fieldname": "enabled", "fieldtype": "Check", "default": "1"},
  {"fieldname": "unchecked", "fieldtype": "Check"},
  {"fieldname": "limit", "fieldtype": "Int", "default": "5"},
  {"fieldname": "absent_int", "fieldtype": "Int"},
  {"fieldname": "amount", "fieldtype": "Currency", "default": "12.5"},
  {"fieldname": "duration", "fieldtype": "Duration", "default": "1200"},
  {"fieldname": "mode", "fieldtype": "Select", "options": "One\nTwo"},
  {"fieldname": "config", "fieldtype": "JSON", "default": "{\"a\":1}"},
  {"fieldname": "secret", "fieldtype": "Data", "default": "classified", "permlevel": 1},
  {"fieldname": "read_only", "fieldtype": "Data", "default": "UTC", "read_only": 1},
  {"fieldname": "masked_secret", "fieldtype": "Data", "default": "hidden", "mask": 1},
  {"fieldname": "session_expiry", "fieldtype": "Data", "default": "170:00"},
  {"fieldname": "enable_password_policy", "fieldtype": "Check", "default": "1"},
  {"fieldname": "minimum_password_score", "fieldtype": "Select", "options": "1\n2\n3\n4", "default": "2"},
  {"fieldname": "allow_consecutive_login_attempts", "fieldtype": "Int", "default": "10"},
  {"fieldname": "allow_login_after_fail", "fieldtype": "Int", "default": "60"},
  {"fieldname": "help", "fieldtype": "HTML"}
 ],
 "permissions": [
  {"role": "System Manager", "read": 1, "write": 1, "create": 1},
  {"role": "System Manager", "permlevel": 1, "read": 1}
 ]
}`, name))
}

// singleDataFixture returns a minimal Single definition with a custom title default.
func singleDataFixture(name, defaultValue string) []byte {
	return []byte(fmt.Sprintf(`{
 "doctype": "DocType", "name": %q, "module": "Emerald Reference", "issingle": 1,
 "fields": [{"fieldname": "title", "fieldtype": "Data", "default": %q}]
}`, name, defaultValue))
}

// tableFieldSingleFixture returns an unsupported Single definition with a table field.
func tableFieldSingleFixture(name string) []byte {
	return []byte(fmt.Sprintf(`{
 "doctype": "DocType", "name": %q, "module": "Emerald Reference", "issingle": 1,
 "fields": [{"fieldname": "items", "fieldtype": "Table", "options": "Other"}]
}`, name))
}

// singleFixtureWithSingleFlag copies a fixture and replaces its issingle flag.
func singleFixtureWithSingleFlag(t *testing.T, data []byte, flag int) []byte {
	t.Helper()
	var source map[string]any
	if err := json.Unmarshal(data, &source); err != nil {
		t.Fatal(err)
	}
	source["issingle"] = flag
	out, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// checkSingleRows verifies text values initialized in the shared Singles table.
func checkSingleRows(t *testing.T, ctx context.Context, db *sql.DB, name string) {
	t.Helper()
	want := map[string]string{
		"title": "Default title", "enabled": "1", "limit": "5", "absent_int": "0",
		"amount": "12.5", "duration": "1200", "mode": "One", "config": `{"a":1}`,
		"secret": "classified", "masked_secret": "hidden", "session_expiry": "170:00",
		"enable_password_policy": "1", "minimum_password_score": "2",
		"allow_consecutive_login_attempts": "10", "allow_login_after_fail": "60",
	}
	rows, err := db.QueryContext(ctx, `SELECT "field", "value" FROM "tabSingles" WHERE "doctype" = $1 AND "value" IS NOT NULL`, name)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := make(map[string]string)
	for rows.Next() {
		var field, value string
		if err := rows.Scan(&field, &value); err != nil {
			t.Fatal(err)
		}
		got[field] = value
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for field, value := range want {
		if got[field] != value {
			t.Errorf("tabSingles %s = %q, want %q", field, got[field], value)
		}
	}
}

// allowPolicy grants the integration reader access to the loaded document.
func allowPolicy(context.Context, *sql.Tx, string, string, document.Document) (document.ReadAccess, error) {
	return document.ReadAccess{Allowed: true}, nil
}

// checkSingleReader verifies typed Single loading and permission-aware exposure.
func checkSingleReader(t *testing.T, ctx context.Context, db *sql.DB, name string) {
	t.Helper()
	reader, err := document.NewReader(site, db, allowPolicy, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := reader.GetDoc(ctx, name, "alias")
	if err != nil {
		t.Fatal(err)
	}
	if doc["name"] != name {
		t.Fatalf("canonical name: %#v", doc["name"])
	}
	if doc["docstatus"] != int64(0) || doc["idx"] != "0" {
		t.Fatalf("Single system fields: docstatus=%#v idx=%#v", doc["docstatus"], doc["idx"])
	}
	if doc["unchecked"] != int64(0) || doc["absent_int"] != int64(0) {
		t.Fatalf("missing numeric fields: unchecked=%#v absent_int=%#v", doc["unchecked"], doc["absent_int"])
	}
	if doc["enabled"] != int64(1) || doc["limit"] != int64(5) || doc["session_expiry"] != "170:00" ||
		doc["allow_consecutive_login_attempts"] != int64(10) || doc["allow_login_after_fail"] != int64(60) {
		t.Fatalf("typed defaults: %#v", doc)
	}
	if amount, ok := doc["amount"].(json.Number); !ok || amount != "12.5" {
		t.Fatalf("Currency value: %#v", doc["amount"])
	}
	if doc["config"] != `{"a":1}` {
		t.Fatalf("JSON value: %#v", doc["config"])
	}
	visible, err := reader.Read(ctx, "reader@example.test", name, "alias")
	if err != nil {
		t.Fatal(err)
	}
	if visible["name"] != name || visible["title"] != "Default title" {
		t.Fatalf("visible Single: %#v", visible)
	}
	if _, ok := visible["secret"]; ok {
		t.Fatal("Read exposed permlevel 1 field")
	}
	if _, ok := visible["masked_secret"]; ok {
		t.Fatal("Read exposed masked field")
	}
	if _, ok := visible["help"]; ok {
		t.Fatal("Read exposed HTML no-value field")
	}
	deniedReader, err := document.NewReader(site, db, func(context.Context, *sql.Tx, string, string, document.Document) (document.ReadAccess, error) {
		return document.ReadAccess{}, nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deniedReader.Read(ctx, "reader@example.test", name, name); !errors.Is(err, document.ErrPermissionDenied) {
		t.Fatalf("denied read: %v", err)
	}
	modified, err := json.Marshal(doc["modified"])
	if err != nil {
		t.Fatal(err)
	}
	updated, err := reader.Update(ctx, "reader@example.test", name, name, func(context.Context, *sql.Tx, string, string, document.Document) (document.UpdateAccess, error) {
		return document.UpdateAccess{Allowed: true}, nil
	}, map[string]json.RawMessage{"modified": modified, "title": json.RawMessage(`"Changed"`), "secret": json.RawMessage(`"overwrite"`), "read_only": json.RawMessage(`"overwrite"`)})
	if err != nil {
		t.Fatalf("Single update: %v", err)
	}
	if updated["name"] != name || updated["title"] != "Changed" {
		t.Fatalf("updated Single: %#v", updated)
	}
	stored, err := reader.GetDoc(ctx, name, name)
	if err != nil || stored["secret"] != "classified" || stored["read_only"] != "overwrite" || updated["read_only"] != stored["read_only"] {
		t.Fatalf("restricted field preservation or read-only save mismatch: returned=%#v stored=%#v err=%v", updated, stored, err)
	}
	if _, err := reader.Update(ctx, "reader@example.test", name, name, func(context.Context, *sql.Tx, string, string, document.Document) (document.UpdateAccess, error) {
		return document.UpdateAccess{Allowed: true}, nil
	}, map[string]json.RawMessage{"modified": modified, "title": json.RawMessage(`"Stale"`)}); !errors.Is(err, document.ErrStaleDocument) {
		t.Fatalf("stale Single update: %v", err)
	}
	rollbackReader, err := document.NewReader(site, db, allowPolicy, nil, rollbackSingleController{name: name})
	if err != nil {
		t.Fatal(err)
	}
	current, err := rollbackReader.GetDoc(ctx, name, name)
	if err != nil {
		t.Fatal(err)
	}
	rollbackModified, _ := json.Marshal(current["modified"])
	if _, err := rollbackReader.Update(ctx, "reader@example.test", name, name, func(context.Context, *sql.Tx, string, string, document.Document) (document.UpdateAccess, error) {
		return document.UpdateAccess{Allowed: true}, nil
	}, map[string]json.RawMessage{"modified": rollbackModified, "title": json.RawMessage(`"Rolled back"`)}); !errors.Is(err, document.ErrValidation) {
		t.Fatalf("rollback update: %v", err)
	}
	current, err = reader.GetDoc(ctx, name, name)
	if err != nil || current["title"] != "Changed" {
		t.Fatalf("Single transaction did not roll back: %#v, %v", current, err)
	}
	if err := reader.Delete(ctx, "reader@example.test", name, name, func(context.Context, *sql.Tx, string, string, document.Document) (bool, error) {
		return true, nil
	}); !errors.Is(err, document.ErrUnsupportedDocType) {
		t.Fatalf("Single delete: %v", err)
	}
	creator, err := document.NewCreator(reader, func(context.Context, *sql.Tx, string, string, string) (document.CreateAccess, error) {
		return document.CreateAccess{Allowed: true}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := creator.Create(ctx, "reader@example.test", name, map[string]json.RawMessage{"title": json.RawMessage(`"New"`)}); !errors.Is(err, document.ErrUnsupportedDocType) {
		t.Fatalf("Single create: %v", err)
	}
	if _, err := reader.List(ctx, "reader@example.test", name, func(context.Context, *sql.Tx, string, string, string) (document.ListAccess, error) {
		return document.ListAccess{Allowed: true}, nil
	}, document.ListOptions{Limit: 10}); !errors.Is(err, document.ErrUnsupportedDocType) {
		t.Fatalf("Single list: %v", err)
	}
}
