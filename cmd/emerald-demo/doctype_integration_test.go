package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"testing"

	"emerald/internal/api"
	"emerald/internal/document"
	"emerald/internal/schema"
	"emerald/internal/web"
)

type authoringOutcome struct {
	Status int            `json:"status"`
	Error  string         `json:"error"`
	Data   map[string]any `json:"data"`
}

// checkDocTypeAuthoring exercises custom DocType creation, its metadata, and writes to the generated table.
func checkDocTypeAuthoring(t *testing.T, ctx context.Context, db *sql.DB, router http.Handler, token string) {
	t.Helper()
	const site = "127.0.0.1"
	const base = "http://" + site
	const path = base + "/api/resource/DocType"
	draft := schema.DocTypeDraft{
		Name: "Browser Project", Module: "Emerald Reference",
		Fields: []schema.DraftField{
			{Name: "title", Type: "Data", Label: "Title", Required: 1},
			{Name: "priority", Type: "Select", Label: "Priority", Options: "Normal\nHigh"},
		},
	}
	// Send the custom definition through the same resource endpoint used by Desk.
	create := func(handler http.Handler, host, credential string, input schema.DocTypeDraft) (demoReply, int) {
		t.Helper()
		payload, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		return requestDemo(t, ctx, handler, http.MethodPost, "http://"+host+"/api/resource/DocType", credential, string(payload))
	}
	deniedSite, err := web.NewServer(map[string]web.Site{
		site: {
			Database: db,
			ReadPolicy: func(context.Context, *sql.Tx, string, string, document.Document) (document.ReadAccess, error) {
				return document.ReadAccess{}, nil
			},
			AuthorPolicy: func(context.Context, *sql.Tx, string, string) (bool, error) {
				return false, nil
			},
			FormPolicy: func(_ context.Context, _ *sql.Tx, _, _, name string) (bool, error) {
				return name == "Demo Task", nil
			},
		},
	}, func(*http.Request, string) (string, error) { return "reader@example.test", nil })
	if err != nil {
		t.Fatal(err)
	}
	observed := make(map[string]authoringOutcome)
	// Keep the selected public response fields for the authoring comparison.
	wantData := func(reply demoReply, status int, keys ...string) authoringOutcome {
		data := make(map[string]any, len(keys))
		for _, key := range keys {
			value := reply.Data[key]
			if n, ok := value.(json.Number); ok {
				value, _ = n.Float64()
			}
			data[key] = value
		}
		return authoringOutcome{Status: status, Error: reply.ErrorType, Data: data}
	}
	// Verify that a failed creation left neither metadata nor a generated table.
	neverPublished := func(name string) {
		t.Helper()
		var catalog, relation bool
		if err := db.QueryRowContext(ctx, `
SELECT EXISTS (SELECT 1 FROM "tabDocType" WHERE "name" = $1),
       pg_catalog.to_regclass($2) IS NOT NULL`, name, `"tab`+name+`"`).Scan(&catalog, &relation); err != nil {
			t.Fatal(err)
		}
		if catalog || relation {
			t.Fatalf("failed save published %q: catalog=%t table=%t", name, catalog, relation)
		}
	}

	denied := draft
	denied.Name = "Denied Browser Project"
	reply, status := create(deniedSite, site, token, denied)
	if status != 403 || reply.ErrorType != "PermissionError" {
		t.Fatalf("unauthorized author got HTTP %d: %+v", status, reply)
	}
	observed["denied"] = wantData(reply, status)
	neverPublished(denied.Name)

	invalid := draft
	invalid.Name, invalid.Fields = "Invalid Browser Project", []schema.DraftField{draft.Fields[0], draft.Fields[0]}
	reply, status = create(router, site, token, invalid)
	if status != 417 || reply.ErrorType != "UniqueFieldnameError" {
		t.Fatalf("duplicate fields got HTTP %d: %+v", status, reply)
	}
	observed["invalid"] = wantData(reply, status)
	neverPublished(invalid.Name)

	if _, err := db.ExecContext(ctx, `ALTER TABLE "tabDocField" ADD CONSTRAINT emerald_test_author_rollback CHECK ("parent" <> 'Rollback Project')`); err != nil {
		t.Fatal(err)
	}
	rollback := draft
	rollback.Name = "Rollback Project"
	reply, status = create(router, site, token, rollback)
	if status != 500 || reply.ErrorType != "InternalServerError" {
		t.Fatalf("forced catalog failure got HTTP %d: %+v", status, reply)
	}
	neverPublished(rollback.Name)

	reply, status = create(router, "unknown.test", token, draft)
	if status != 404 {
		t.Fatalf("unknown site got HTTP %d: %+v", status, reply)
	}
	neverPublished(draft.Name)

	reply, status = create(router, site, token, draft)
	if status != 200 || reply.Data["name"] != draft.Name || reply.Data["custom"] != json.Number("1") {
		t.Fatalf("save got HTTP %d: %+v", status, reply)
	}
	observed["saved"] = wantData(reply, status, "doctype", "name", "module", "custom", "autoname")
	reply, status = requestDemo(t, ctx, router, http.MethodPost, path, token,
		`{"name":"Browser Project","module":"Another Module","fields":[{"fieldname":"other","fieldtype":"Text","label":"Other"}]}`)
	if status != 409 || reply.ErrorType != "DuplicateEntryError" {
		t.Fatalf("existing DocType got HTTP %d: %+v", status, reply)
	}
	observed["duplicate"] = wantData(reply, status)

	listRequest := httptest.NewRequestWithContext(ctx, http.MethodGet, base+api.DocTypeListPath, nil)
	listRequest.Header.Set("Authorization", "Bearer "+token)
	list := httptest.NewRecorder()
	router.ServeHTTP(list, listRequest)
	var directory struct {
		Message []string `json:"message"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &directory); err != nil || list.Code != 200 ||
		!slices.Contains(directory.Message, draft.Name) || slices.Contains(directory.Message, rollback.Name) {
		t.Fatalf("DocType list HTTP %d: %s (%v)", list.Code, list.Body, err)
	}
	list = httptest.NewRecorder()
	deniedSite.ServeHTTP(list, listRequest)
	if err := json.Unmarshal(list.Body.Bytes(), &directory); err != nil || list.Code != 200 ||
		!slices.Equal(directory.Message, []string{"Demo Task"}) {
		t.Fatalf("restricted DocType list HTTP %d: %s (%v)", list.Code, list.Body, err)
	}

	formRequest := httptest.NewRequestWithContext(ctx, http.MethodGet, base+api.FormMetadataPath+"?doctype=Browser+Project", nil)
	formRequest.Header.Set("Authorization", "Bearer "+token)
	form := httptest.NewRecorder()
	router.ServeHTTP(form, formRequest)
	var metadata deskMetadataResponse
	if err := json.Unmarshal(form.Body.Bytes(), &metadata); err != nil || form.Code != 200 ||
		len(metadata.Docs) != 1 || len(metadata.Docs[0].Fields) != 2 || metadata.Docs[0].Module != draft.Module {
		t.Fatalf("generated form HTTP %d: %s (%v)", form.Code, form.Body, err)
	}
	project := base + "/api/resource/Browser%20Project"
	record, status := requestDemo(t, ctx, router, http.MethodPost, project, token, `{"title":"First project"}`)
	name, ok := record.Data["name"].(string)
	if status != 200 || !ok || record.Data["priority"] != "Normal" {
		t.Fatalf("new record HTTP %d: %+v", status, record)
	}
	observed["record"] = wantData(record, status, "doctype", "title", "priority")
	record, status = requestDemo(t, ctx, router, http.MethodGet, project+"/"+name, token, "")
	if status != 200 || record.Data["title"] != "First project" || record.Data["name"] != name {
		t.Fatalf("reopened record HTTP %d: %+v", status, record)
	}
	observed["reopened"] = wantData(record, status, "doctype", "title", "priority")

	capturePath := os.Getenv("EMERALD_M5_AUTHOR_OBSERVATIONS")
	if capturePath == "" {
		return
	}
	capture, err := os.ReadFile(capturePath)
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Commit   string `json:"framework_commit"`
		Metadata struct {
			Status int                 `json:"status"`
			Fields []schema.DraftField `json:"fields"`
		} `json:"metadata"`
	}
	var cases map[string]json.RawMessage
	if err := json.Unmarshal(capture, &oracle); err != nil || json.Unmarshal(capture, &cases) != nil ||
		oracle.Commit != "8b19f8c8e334b48e14ecee7231a1a98774c2ebd5" || oracle.Metadata.Status != form.Code {
		t.Fatalf("unexpected authoring reference capture: %v", err)
	}
	for key, actual := range observed {
		var expected authoringOutcome
		if err := json.Unmarshal(cases[key], &expected); err != nil || !reflect.DeepEqual(actual, expected) {
			t.Errorf("%s differs from oracle: got %+v, want %+v (%v)", key, actual, expected, err)
		}
	}
	for i, field := range metadata.Docs[0].Fields {
		actual := schema.DraftField{
			Name: field.FieldName, Type: field.FieldType, Label: field.Label, Required: field.Required, Options: field.Options,
		}
		if i >= len(oracle.Metadata.Fields) || actual != oracle.Metadata.Fields[i] {
			t.Errorf("field %d differs from oracle: %+v", i, actual)
		}
	}
}
