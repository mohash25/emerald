package document

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	m3FrameworkCommit = "8b19f8c8e334b48e14ecee7231a1a98774c2ebd5"
	m3ToDoName        = "TODO-M3-READ-INTEGRATION"
	m3Site            = "reference-a.test"
	m3Reader          = "reader@example.test"
	m3Owner           = "owner@example.test"
	m3Assigner        = "assigner@example.test"
)

type frappeObservations struct {
	Endpoint        string              `json:"endpoint"`
	FrameworkCommit string              `json:"framework_commit"`
	Observations    []frappeObservation `json:"observations"`
}

type frappeObservation struct {
	Case        string   `json:"case"`
	Status      int      `json:"status"`
	ErrorType   string   `json:"exc_type"`
	StatusField string   `json:"status_field"`
	Priority    string   `json:"priority"`
	VisibleKeys []string `json:"visible_keys"`
}

// TestReaderPostgresIntegration checks loading and permission evaluation against
// temporary PostgreSQL tables. Set EMERALD_M3_TEST_DSN to opt in.
func TestReaderPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("EMERALD_M3_TEST_DSN")
	if dsn == "" {
		t.Skip("set EMERALD_M3_TEST_DSN to run PostgreSQL integration checks")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open PostgreSQL test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// PostgreSQL temporary tables belong to one session. Keeping a single
	// connection lets the reader use the table without touching persistent data.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("connect to PostgreSQL test database: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
CREATE TEMP TABLE "tabDocType" (
	"name" text PRIMARY KEY, "istable" integer, "is_virtual" integer, "issingle" integer
);
CREATE TEMP TABLE "tabDocField" (
	"parent" text, "parenttype" text DEFAULT 'DocType', "parentfield" text DEFAULT 'fields',
	"idx" integer, "fieldname" text, "fieldtype" text, "options" text,
	"permlevel" integer, "is_virtual" integer, "mask" integer
);
INSERT INTO "tabDocType" ("name") VALUES ('ToDo');
INSERT INTO "tabDocField" ("parent", "idx", "fieldname", "fieldtype") VALUES
	('ToDo', 1, 'description', 'Text'), ('ToDo', 2, 'status', 'Select'),
	('ToDo', 3, 'priority', 'Select'), ('ToDo', 4, 'date', 'Date'),
	('ToDo', 5, 'allocated_to', 'Link'), ('ToDo', 6, 'assigned_by', 'Link');
CREATE TEMP TABLE "tabToDo" (
	"name" text PRIMARY KEY,
	"description" text,
	"status" text,
	"priority" text,
	"date" date,
	"allocated_to" text,
	"assigned_by" text,
	"owner" text
) ON COMMIT PRESERVE ROWS`); err != nil {
		t.Fatalf("create temporary ToDo table: %v", err)
	}
	if _, err := db.ExecContext(ctx, `SET DateStyle TO 'SQL, DMY'`); err != nil {
		t.Fatalf("set non-ISO DateStyle: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
INSERT INTO pg_temp."tabToDo"
	("name", "description", "status", "priority", "date", "allocated_to", "assigned_by", "owner")
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		m3ToDoName, "M3 permission probe", "Open", "Medium", "2025-01-02",
		m3Reader, m3Assigner, m3Owner); err != nil {
		t.Fatalf("seed temporary ToDo row: %v", err)
	}

	reader, err := NewReader(m3Site, db, fixturePolicy)
	if err != nil {
		t.Fatalf("create ToDo reader: %v", err)
	}
	for _, actor := range []string{m3Reader, m3Owner, m3Assigner} {
		doc, err := reader.Read(ctx, m3Site, actor, "ToDo", m3ToDoName)
		if err != nil {
			t.Fatalf("read for permitted actor %q: %v", actor, err)
		}
		for key, expected := range map[string]string{
			"doctype": "ToDo", "name": m3ToDoName, "description": "M3 permission probe",
			"status": "Open", "priority": "Medium", "date": "2025-01-02",
			"allocated_to": m3Reader, "assigned_by": m3Assigner, "owner": m3Owner,
		} {
			assertDocumentString(t, doc, key, expected)
		}
	}

	missing, missingErr := reader.Read(ctx, m3Site, m3Reader, "ToDo", "TODO-M3-MISSING")
	if !errors.Is(missingErr, ErrNotFound) || missing != nil {
		t.Fatalf("missing ToDo returned document %+v and error %v", missing, missingErr)
	}
	denied, deniedErr := reader.Read(ctx, m3Site, "unrelated@example.test", "ToDo", m3ToDoName)
	if !errors.Is(deniedErr, ErrPermissionDenied) || denied != nil {
		t.Fatalf("denied ToDo returned document %+v and error %v", denied, deniedErr)
	}
	_, mismatchErr := reader.Read(ctx, "reference-b.test", m3Reader, "ToDo", m3ToDoName)
	if !errors.Is(mismatchErr, ErrSiteMismatch) {
		t.Fatalf("mismatched site: want ErrSiteMismatch, got %v", mismatchErr)
	}

	checkSecondDocType(t, ctx, db, reader)
	if path := os.Getenv("EMERALD_M3_FRAPPE_OBSERVATIONS"); path != "" {
		compareFrappeObservations(t, path, reader, ctx)
	}
}

func compareFrappeObservations(t *testing.T, path string, reader *Reader, ctx context.Context) {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved Frappe observations: %v", err)
	}
	var saved frappeObservations
	if err := json.Unmarshal(contents, &saved); err != nil {
		t.Fatalf("decode saved Frappe observations: %v", err)
	}
	if saved.Endpoint != "GET /api/resource/ToDo/<name>" || saved.FrameworkCommit != m3FrameworkCommit {
		t.Fatalf("unexpected Frappe observation provenance: endpoint %q, commit %q", saved.Endpoint, saved.FrameworkCommit)
	}
	byCase := make(map[string]frappeObservation, len(saved.Observations))
	for _, observation := range saved.Observations {
		byCase[observation.Case] = observation
	}

	assigned, err := reader.Read(ctx, m3Site, m3Reader, "ToDo", m3ToDoName)
	if err != nil {
		t.Fatalf("read assigned ToDo: %v", err)
	}
	compareFrappeSuccess(t, byCase["assigned user"], assigned)

	_, err = reader.Read(ctx, m3Site, m3Reader, "ToDo", "TODO-M3-MISSING")
	compareFrappeError(t, byCase["missing record"], err, ErrNotFound, "DoesNotExistError")
	_, err = reader.Read(ctx, m3Site, "unrelated@example.test", "ToDo", m3ToDoName)
	compareFrappeError(t, byCase["unrelated user"], err, ErrPermissionDenied, "PermissionError")
}

func compareFrappeSuccess(t *testing.T, observation frappeObservation, doc Document) {
	t.Helper()
	if observation.Case != "assigned user" || observation.Status != 200 {
		t.Fatalf("saved assigned-user observation is incomplete: %+v", observation)
	}
	assertDocumentString(t, doc, "status", observation.StatusField)
	assertDocumentString(t, doc, "priority", observation.Priority)
	visible := make(map[string]bool, len(observation.VisibleKeys))
	for _, key := range observation.VisibleKeys {
		visible[key] = true
	}
	for key := range doc {
		if !visible[key] {
			t.Errorf("Emerald exposes %q, which is absent from Frappe's visible projection", key)
		}
	}
	for _, key := range []string{"doctype", "name", "description", "status", "priority", "date", "allocated_to", "assigned_by", "owner"} {
		if !visible[key] {
			t.Errorf("saved Frappe observation does not include expected field %q", key)
		}
	}
}

func compareFrappeError(t *testing.T, observation frappeObservation, err, want error, wantType string) {
	t.Helper()
	if observation.Status == 0 || observation.ErrorType != wantType {
		t.Fatalf("saved Frappe error observation is incomplete: %+v", observation)
	}
	if err == nil {
		t.Fatalf("Frappe error %s unexpectedly matched a successful local read", observation.ErrorType)
	}
	if !errors.Is(err, want) {
		t.Fatalf("Frappe HTTP %d %s maps to %v, got %v", observation.Status, observation.ErrorType, want, err)
	}
	if (errors.Is(err, ErrNotFound) && observation.Status != 404) ||
		(errors.Is(err, ErrPermissionDenied) && observation.Status != 403) {
		t.Fatalf("Frappe HTTP status %d does not match local error %v", observation.Status, err)
	}
}

func assertDocumentString(t *testing.T, doc Document, key, want string) {
	t.Helper()
	if got, ok := doc[key].(string); !ok || got != want {
		t.Errorf("%s = %v, want %q", key, doc[key], want)
	}
}

func fixturePolicy(_ context.Context, _ *sql.Tx, _ string, actor string, doc Document) (ReadAccess, error) {
	switch actor {
	case "manager@example.test":
		return ReadAccess{Allowed: true, PermLevels: []int{1}}, nil
	default:
		matches := doc["owner"] == actor
		if doc["doctype"] == "ToDo" {
			matches = matches || doc["allocated_to"] == actor || doc["assigned_by"] == actor
		}
		return ReadAccess{Allowed: matches}, nil
	}
}

func checkSecondDocType(t *testing.T, ctx context.Context, db *sql.DB, reader *Reader) {
	t.Helper()
	// This DocType becomes available after NewReader, with no registration.
	if _, err := db.ExecContext(ctx, `
INSERT INTO "tabDocType" ("name", "istable", "is_virtual") VALUES
	('Read Fixture', 0, 0), ('Fixture "Line', 1, 0), ('Virtual Fixture', 0, 1);
INSERT INTO "tabDocField" ("parent", "idx", "fieldname", "fieldtype", "options", "permlevel", "mask") VALUES
	('Read Fixture', 1, 'payload"data', 'JSON', NULL, 0, 0),
	('Read Fixture', 2, 'optional', 'Data', NULL, 0, 0),
	('Read Fixture', 3, 'private', 'Data', NULL, 1, 0),
	('Read Fixture', 4, 'masked', 'Data', NULL, 0, 1),
	('Read Fixture', 5, 'items', 'Table', 'Fixture "Line', 0, 0),
	('Read Fixture', 6, 'choices', 'Table MultiSelect', 'Fixture "Line', 0, 0),
	('Read Fixture', 7, 'private_items', 'Table', 'Fixture "Line', 1, 0),
	('Fixture "Line', 1, 'amount', 'Currency', NULL, 0, 0),
	('Fixture "Line', 2, 'private', 'Data', NULL, 1, 0);
CREATE TEMP TABLE "tabRead Fixture" (
	"name" text PRIMARY KEY, "owner" text, "payload""data" jsonb, "optional" text,
	"private" text, "masked" text, "legacy" text
);
CREATE TEMP TABLE "tabFixture ""Line" (
	"name" text PRIMARY KEY, "parent" text, "parenttype" text, "parentfield" text,
	"idx" integer, "amount" numeric, "private" text, "legacy" text
);
INSERT INTO "tabFixture ""Line" VALUES
	('line-2', 'fixture-1', 'Read Fixture', 'items', 2, 2.0, 'restricted', 'legacy child'),
	('line-1', 'fixture-1', 'Read Fixture', 'items', 1, 9007199254740993.1234, 'restricted', NULL),
	('choice-1', 'fixture-1', 'Read Fixture', 'choices', 1, 3.5, NULL, NULL),
	('wrong-type', 'fixture-1', 'Other', 'items', 0, 0, NULL, NULL),
	('wrong-field', 'fixture-1', 'Read Fixture', 'other', 0, 0, NULL, NULL),
	('wrong-name', 'fixture-2', 'Read Fixture', 'items', 0, 0, NULL, NULL)`); err != nil {
		t.Fatalf("create document fixtures: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
INSERT INTO "tabRead Fixture" VALUES
	('fixture-1', $1, '{"nested":null,"exact":9007199254740993123456789}', NULL,
	'restricted', 'masked value', 'legacy parent')`, m3Reader); err != nil {
		t.Fatalf("seed document fixture: %v", err)
	}

	full, err := reader.GetDoc(ctx, m3Site, "Read Fixture", "fixture-1")
	if err != nil {
		t.Fatal(err)
	}
	assertDocumentString(t, full, "legacy", "legacy parent")
	assertDocumentString(t, full, "private", "restricted")
	if value, exists := full["optional"]; !exists || value != nil {
		t.Fatalf("loaded SQL NULL: value %v, present %v", value, exists)
	}
	fullItems := assertChildRows(t, full, "items", "line-1", "line-2")
	assertDocumentString(t, fullItems[1], "legacy", "legacy child")

	doc, err := reader.Read(ctx, m3Site, m3Reader, "Read Fixture", "fixture-1")
	if err != nil {
		t.Fatal(err)
	}
	assertDocumentString(t, doc, "doctype", "Read Fixture")
	payload, ok := doc[`payload"data`].(map[string]any)
	nested, hasNested := payload["nested"]
	if !ok || !hasNested || nested != nil || payload["exact"] != json.Number("9007199254740993123456789") {
		t.Fatalf("unexpected nested JSON values: %#v", doc[`payload"data`])
	}
	for _, field := range []string{"legacy", "optional", "private", "masked", "private_items"} {
		if _, exists := doc[field]; exists {
			t.Errorf("client document exposes %q", field)
		}
	}
	items := assertChildRows(t, doc, "items", "line-1", "line-2")
	assertDocumentString(t, items[0], "doctype", `Fixture "Line`)
	if amount := items[0]["amount"]; amount != json.Number("9007199254740993.1234") {
		t.Errorf("unexpected exact amount %#v", amount)
	}
	for _, field := range []string{"private", "legacy"} {
		if _, exists := items[1][field]; exists {
			t.Errorf("client child exposes %q", field)
		}
	}
	assertChildRows(t, doc, "choices", "choice-1")

	privileged, err := reader.Read(ctx, m3Site, "manager@example.test", "Read Fixture", "fixture-1")
	if err != nil {
		t.Fatal(err)
	}
	assertDocumentString(t, privileged, "private", "restricted")
	privilegedItems := assertChildRows(t, privileged, "items", "line-1", "line-2")
	assertDocumentString(t, privilegedItems[0], "private", "restricted")
	assertChildRows(t, privileged, "private_items")

	for _, test := range []struct {
		doctype string
		name    string
		want    error
	}{
		{`Fixture "Line`, "line-1", ErrPermissionDenied},
		{"Unregistered", "fixture-1", ErrUnknownDocType},
		{"Virtual Fixture", "fixture-1", ErrUnsupportedDocType},
		{"Read Fixture", "fixture-1' OR TRUE --", ErrNotFound},
	} {
		got, err := reader.Read(ctx, m3Site, m3Reader, test.doctype, test.name)
		if got != nil || !errors.Is(err, test.want) {
			t.Errorf("read %q %q: got %v, %v, want %v", test.doctype, test.name, got, err, test.want)
		}
	}
}

func assertChildRows(t *testing.T, doc Document, field string, names ...string) []Document {
	t.Helper()
	rows, ok := doc[field].([]Document)
	if !ok || rows == nil || len(rows) != len(names) {
		t.Fatalf("%s = %#v, want child rows %v", field, doc[field], names)
	}
	for index, name := range names {
		assertDocumentString(t, rows[index], "name", name)
	}
	return rows
}
