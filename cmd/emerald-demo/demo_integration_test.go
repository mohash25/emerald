package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"emerald/internal/document"
	"emerald/internal/web"
)

// TestDemoCreateAndRead checks the demo's generated record schema, resource operations, and Desk entry points.
func TestDemoCreateAndRead(t *testing.T) {
	dsn := os.Getenv("EMERALD_M3_DEMO_DSN")
	if dsn == "" {
		t.Skip("set EMERALD_M3_DEMO_DSN to a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("open demo fixture database")
	}
	t.Cleanup(func() { _ = db.Close() })
	definition, err := os.ReadFile(filepath.Join("..", "..", definitionRoot, "demo_task", "demo_task.json"))
	if err != nil {
		t.Fatal(err)
	}
	noteDefinition, err := os.ReadFile(filepath.Join("..", "..", definitionRoot, "demo_note", "demo_note.json"))
	if err != nil {
		t.Fatal(err)
	}
	const token = "integration-demo-only"
	const resource = "/api/resource/Demo%20Task"
	router, err := newDemo(ctx, db, "127.0.0.1", token, nil, definition, noteDefinition)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, host, bearer, payload, wantType string
		status                                int
	}{
		{"unknown host", "unknown.test", token, `{"title":"Unauthorized"}`, "DoesNotExistError", http.StatusNotFound},
		{"invalid token", "127.0.0.1", "invalid", `{"title":"Unauthorized"}`, "AuthenticationError", http.StatusUnauthorized},
		{"missing title", "127.0.0.1", token, `{"completed":0}`, "MandatoryError", http.StatusExpectationFailed},
		{"client owner", "127.0.0.1", token, `{"title":"Forged","owner":"other@example.test"}`, "ValidationError", http.StatusBadRequest},
		{"excess precision", "127.0.0.1", token, `{"title":"Invalid","estimate":1.1234567891}`, "ValidationError", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply, status := requestDemo(t, ctx, router, http.MethodPost, "http://"+tc.host+resource, tc.bearer, tc.payload)
			if status != tc.status || reply.ErrorType != tc.wantType || reply.Data != nil {
				t.Fatalf("got HTTP %d with %+v, want %d %s", status, reply, tc.status, tc.wantType)
			}
		})
	}
	created, createdStatus := requestDemo(t, ctx, router, http.MethodPost, "http://127.0.0.1"+resource, token,
		`{"title":"See the generated DocType","estimate":12.5,"completed":1}`)
	id, ok := created.Data["name"].(string)
	if createdStatus != http.StatusOK || !ok || len(id) != 10 || created.Data["owner"] != demoActor {
		t.Fatalf("unexpected create response HTTP %d: %+v", createdStatus, created)
	}
	read, readStatus := requestDemo(t, ctx, router, http.MethodGet, "http://127.0.0.1"+resource+"/"+id, token, "")
	if readStatus != http.StatusOK || read.Data["name"] != id || read.Data["title"] != "See the generated DocType" ||
		read.Data["estimate"] != json.Number("12.500000000") || read.Data["completed"] != json.Number("1") {
		t.Fatalf("unexpected read response HTTP %d: %+v", readStatus, read)
	}
	compareDemoObservation(t, "EMERALD_M3_DEMO_OBSERVATIONS", "missing_title", created, createdStatus, read, readStatus)

	exact, status := requestDemo(t, ctx, router, http.MethodPost, "http://127.0.0.1"+resource, token,
		`{"title":"Owner's estimate","estimate":900719925474.123456789}`)
	if status != http.StatusOK || exact.Data["estimate"] != json.Number("900719925474.123456789") || exact.Data["completed"] != json.Number("0") {
		t.Fatalf("exact estimate or default changed: HTTP %d %+v", status, exact)
	}
	var rows int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM "tabDemo Task"`).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("expected only the two successful creates, got %d: %v", rows, err)
	}
	checkSecondDocType(t, ctx, db, router, token)
	checkFormMetadata(t, ctx, router, token)
	checkBrowserSession(t, ctx, router, token)
	checkDocTypeAuthoring(t, ctx, db, router, token)
}

type demoReply struct {
	Data      map[string]any  `json:"data"`
	Message   json.RawMessage `json:"message"`
	ErrorType string          `json:"exc_type"`
}

// requestDemo sends an authenticated request to the demo router and decodes its public response.
func requestDemo(t *testing.T, ctx context.Context, router http.Handler, method, url, token, payload string) (demoReply, int) {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(ctx, method, url, strings.NewReader(payload))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)
	var reply demoReply
	decoder := json.NewDecoder(recorder.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&reply); err != nil {
		t.Fatalf("decode demo response HTTP %d: %v", recorder.Code, err)
	}
	return reply, recorder.Code
}

// checkSecondDocType exercises the same resource paths with a different DocType and field types.
func checkSecondDocType(t *testing.T, ctx context.Context, db *sql.DB, router http.Handler, token string) {
	t.Helper()
	const url = "http://127.0.0.1/api/resource/Demo%20Note"
	for _, tc := range []struct {
		body, exception string
		status          int
	}{
		{`{"state":"Draft"}`, "MandatoryError", 417},
		{`{"subject":"Invalid","state":"Unknown"}`, "ValidationError", 417},
		{`{"subject":"Restricted","private_note":"private"}`, "PermissionError", 403},
	} {
		reply, status := requestDemo(t, ctx, router, http.MethodPost, url, token, tc.body)
		if status != tc.status || reply.ErrorType != tc.exception || reply.Data != nil {
			t.Fatalf("Demo Note error: HTTP %d %+v, want %d %s", status, reply, tc.status, tc.exception)
		}
	}

	restricted, err := web.NewServer(map[string]web.Site{
		"127.0.0.1": {Database: db, ReadPolicy: func(context.Context, *sql.Tx, string, string, document.Document) (document.ReadAccess, error) {
			return document.ReadAccess{}, nil
		}, CreatePolicy: func(_ context.Context, _ *sql.Tx, _, actor, _ string) (document.CreateAccess, error) {
			return document.CreateAccess{Allowed: actor == "create-only@example.test", PermLevels: []int{1}}, nil
		}},
	}, func(r *http.Request, _ string) (string, error) {
		if r.Header.Get("Authorization") == "Bearer create-only" {
			return "create-only@example.test", nil
		}
		return demoActor, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	denial, status := requestDemo(t, ctx, restricted, http.MethodPost, url, token, `{"subject":"Denied"}`)
	if status != http.StatusForbidden || denial.ErrorType != "PermissionError" {
		t.Fatalf("denied actor: HTTP %d %+v", status, denial)
	}

	created, createdStatus := requestDemo(t, ctx, router, http.MethodPost, url, token,
		`{"doctype":"Demo Task","subject":"A second DocType","publish_on":"2026-01-02","details":{"count":9007199254740993123}}`)
	id, ok := created.Data["name"].(string)
	if createdStatus != http.StatusOK || !ok || len(id) != 10 || created.Data["owner"] != demoActor {
		t.Fatalf("unexpected Note create HTTP %d: %+v", createdStatus, created)
	}
	read, readStatus := requestDemo(t, ctx, router, http.MethodGet, url+"/"+id, token, "")
	details, _ := read.Data["details"].(map[string]any)
	if readStatus != http.StatusOK || read.Data["name"] != id || read.Data["doctype"] != "Demo Note" ||
		read.Data["subject"] != "A second DocType" || read.Data["state"] != "Draft" ||
		read.Data["copies"] != json.Number("0") || read.Data["publish_on"] != "2026-01-02" ||
		details["count"] != json.Number("9007199254740993123") {
		t.Fatalf("unexpected Note read HTTP %d: %+v", readStatus, read)
	}
	compareDemoObservation(t, "EMERALD_M3_CREATE_OBSERVATIONS", "missing_subject", created, createdStatus, read, readStatus)
	var rows int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM "tabDemo Note"`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("expected only the approved Note to be written, got %d: %v", rows, err)
	}

	identity, status := requestDemo(t, ctx, restricted, http.MethodPost, url, "create-only",
		`{"subject":"Write only","private_note":"restricted value"}`)
	identifier, ok := identity.Data["name"].(string)
	if status != http.StatusOK || !ok || len(identity.Data) != 2 || identity.Data["doctype"] != "Demo Note" {
		t.Fatalf("actor without read access received HTTP %d %+v", status, identity)
	}
	var stored string
	if err := db.QueryRowContext(ctx, `SELECT "private_note" FROM "tabDemo Note" WHERE "name" = $1`, identifier).Scan(&stored); err != nil || stored != "restricted value" {
		t.Fatalf("the granted field write did not persist: %v", err)
	}
	blockedRead, status := requestDemo(t, ctx, restricted, http.MethodGet, url+"/"+identifier, "create-only", "")
	if status != http.StatusForbidden || blockedRead.ErrorType != "PermissionError" {
		t.Fatalf("create-only actor could read record: HTTP %d %+v", status, blockedRead)
	}
}

// compareDemoObservation compares the resource response and required-field error with the saved oracle.
func compareDemoObservation(t *testing.T, env, missingField string, created demoReply, createdStatus int, read demoReply, readStatus int) {
	t.Helper()
	path := os.Getenv(env)
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	type observedResponse struct {
		Status      int            `json:"status"`
		Data        map[string]any `json:"data"`
		NameLength  int            `json:"name_length"`
		NameMatches bool           `json:"name_matches"`
	}
	type errorResponse struct {
		Status    int    `json:"status"`
		ErrorType string `json:"exc_type"`
	}
	var observed struct {
		Commit         string           `json:"framework_commit"`
		Create         observedResponse `json:"create"`
		Read           observedResponse `json:"read"`
		MissingTitle   errorResponse    `json:"missing_title"`
		MissingSubject errorResponse    `json:"missing_subject"`
		InvalidSelect  errorResponse    `json:"invalid_select"`
	}
	if err := json.Unmarshal(data, &observed); err != nil {
		t.Fatal(err)
	}
	missing := observed.MissingTitle
	if missingField == "missing_subject" {
		missing = observed.MissingSubject
		if observed.InvalidSelect != (errorResponse{417, "ValidationError"}) {
			t.Fatalf("unexpected Frappe Select outcome: %+v", observed.InvalidSelect)
		}
	}
	if observed.Commit != "8b19f8c8e334b48e14ecee7231a1a98774c2ebd5" ||
		observed.Create.Status != createdStatus || observed.Create.NameLength != len(created.Data["name"].(string)) ||
		observed.Read.Status != readStatus || !observed.Read.NameMatches ||
		missing.Status != http.StatusExpectationFailed || missing.ErrorType != "MandatoryError" {
		t.Fatalf("unexpected pinned Frappe observation: %+v", observed)
	}
	for _, comparison := range []struct {
		got  map[string]any
		want map[string]any
	}{{created.Data, observed.Create.Data}, {read.Data, observed.Read.Data}} {
		for key, expected := range comparison.want {
			value := comparison.got[key]
			if number, ok := value.(json.Number); ok {
				// The oracle fixture uses an exactly representable decimal.
				value, err = number.Float64()
				if err != nil {
					t.Fatal(err)
				}
			}
			if value != expected {
				t.Errorf("%s = %v, pinned Frappe returned %v", key, value, expected)
			}
		}
	}
}
