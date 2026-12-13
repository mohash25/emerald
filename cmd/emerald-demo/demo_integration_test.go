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
)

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
	definition, err := os.ReadFile(filepath.Join("..", "..", definitionPath))
	if err != nil {
		t.Fatal(err)
	}
	const token = "integration-demo-only"
	const resource = "/api/resource/Demo%20Task"
	router, err := newDemo(ctx, db, "127.0.0.1", token, definition)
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
	compareDemoObservation(t, created, createdStatus, read, readStatus)

	exact, status := requestDemo(t, ctx, router, http.MethodPost, "http://127.0.0.1"+resource, token,
		`{"title":"Owner's estimate","estimate":900719925474.123456789}`)
	if status != http.StatusOK || exact.Data["estimate"] != json.Number("900719925474.123456789") || exact.Data["completed"] != json.Number("0") {
		t.Fatalf("exact estimate or default changed: HTTP %d %+v", status, exact)
	}
	var rows int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM "tabDemo Task"`).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("expected only the two successful creates, got %d: %v", rows, err)
	}
}

type demoReply struct {
	Data      map[string]any `json:"data"`
	ErrorType string         `json:"exc_type"`
}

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

func compareDemoObservation(t *testing.T, created demoReply, createdStatus int, read demoReply, readStatus int) {
	t.Helper()
	path := os.Getenv("EMERALD_M3_DEMO_OBSERVATIONS")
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
	var observed struct {
		Commit       string           `json:"framework_commit"`
		Create       observedResponse `json:"create"`
		Read         observedResponse `json:"read"`
		MissingTitle struct {
			Status    int    `json:"status"`
			ErrorType string `json:"exc_type"`
		} `json:"missing_title"`
	}
	if err := json.Unmarshal(data, &observed); err != nil {
		t.Fatal(err)
	}
	if observed.Commit != "8b19f8c8e334b48e14ecee7231a1a98774c2ebd5" ||
		observed.Create.Status != createdStatus || observed.Create.NameLength != len(created.Data["name"].(string)) ||
		observed.Read.Status != readStatus || !observed.Read.NameMatches ||
		observed.MissingTitle.Status != http.StatusExpectationFailed || observed.MissingTitle.ErrorType != "MandatoryError" {
		t.Fatalf("unexpected pinned Frappe observation: %+v", observed)
	}
	for _, comparison := range []struct {
		got  map[string]any
		want map[string]any
	}{{created.Data, observed.Create.Data}, {read.Data, observed.Read.Data}} {
		for _, key := range []string{"doctype", "title", "completed", "estimate"} {
			value := comparison.got[key]
			if number, ok := value.(json.Number); ok {
				// The oracle fixture uses an exactly representable decimal.
				value, err = number.Float64()
				if err != nil {
					t.Fatal(err)
				}
			}
			if value != comparison.want[key] {
				t.Errorf("%s = %v, pinned Frappe returned %v", key, value, comparison.want[key])
			}
		}
	}
}
