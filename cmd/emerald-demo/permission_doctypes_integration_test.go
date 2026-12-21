package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"testing"
	"time"

	"emerald/internal/api"
	"emerald/internal/document"
	"emerald/internal/metadata"
	"emerald/internal/schema"
)

// TestPermissionDocTypesOracle compares Core permission records, parent links, and repeat bootstrap with Frappe.
func TestPermissionDocTypesOracle(t *testing.T) {
	dsn, capture := os.Getenv("EMERALD_PERMISSION_MODEL_DSN"), os.Getenv("EMERALD_PERMISSION_MODEL_ORACLE")
	if dsn == "" || capture == "" {
		t.Skip("set a fresh permissions model database and the native Frappe capture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	type typeInfo struct {
		IsTable int `json:"istable"`
		Module  string
	}
	var oracle struct {
		Types        map[string]typeInfo
		Fields       map[string][]any
		RoleRow      []any `json:"role_row"`
		BaseRule     []any `json:"base_rule"`
		Override     []any
		UserRule     map[string]bool `json:"user_rule"`
		LinkedDelete struct {
			Status int
			Error  string
		} `json:"linked_delete"`
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const site, admin, buyer = "permission-model.test", "model-admin", "model-buyer"
	const target = "Model Target"
	definition := []byte(`{"doctype":"DocType","name":"Model Target","fields":[{"fieldname":"title","fieldtype":"Data"}],"permissions":[{"role":"Model Role","read":1,"write":1}]}`)
	router, err := buildDemo(ctx, db, site, admin, buyer, nil, definition)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the permission APIs and assert their public HTTP status.
	invoke := func(method, path, token, body string, want int) demoReply {
		t.Helper()
		reply, status := requestDemo(t, ctx, router, method, "http://"+site+path, token, body)
		if status != want {
			t.Fatalf("%s %s returned HTTP %d %+v, want %d", method, path, status, reply, want)
		}
		return reply
	}
	reader, err := document.NewReader(site, db, func(context.Context, *sql.Tx, string, string, document.Document) (document.ReadAccess, error) {
		return document.ReadAccess{Allowed: true}, nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Read a stored Core document through the trusted reader to inspect its child relationships.
	get := func(doctype, name string) document.Document {
		t.Helper()
		doc, err := reader.GetDoc(ctx, doctype, name)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for name, expected := range oracle.Types {
		var got typeInfo
		err := tx.QueryRowContext(ctx, `SELECT istable, source_json->>'module' FROM "tabDocType" WHERE name = $1`, name).Scan(&got.IsTable, &got.Module)
		if err != nil || got != expected {
			t.Fatalf("metadata for %s differs from oracle: %+v (%v)", name, got, err)
		}
	}
	for key, spec := range map[string][2]string{
		"user_roles": {"User", "roles"}, "doctype_permissions": {"DocType", "permissions"},
		"has_role": {"Has Role", "role"}, "for_value": {"User Permission", "for_value"},
		"custom_parent": {"Custom DocPerm", "parent"},
	} {
		meta, err := metadata.LoadDocType(ctx, tx, spec[0])
		if err != nil {
			t.Fatal(err)
		}
		var actual []any
		for _, field := range meta.Fields {
			if field.Name == spec[1] {
				actual = []any{field.Type, nil}
				if field.Options != "" {
					actual[1] = field.Options
				}
				break
			}
		}
		if !reflect.DeepEqual(actual, oracle.Fields[key]) {
			t.Fatalf("%v: got %v, oracle %v", spec, actual, oracle.Fields[key])
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	base := get("DocType", target)["permissions"].([]document.Document)[0]
	if got := []any{base["parent"] == target, base["parenttype"], base["parentfield"]}; !reflect.DeepEqual(got, oracle.BaseRule) {
		t.Fatalf("base DocPerm parent differs from oracle: %v", got)
	}
	invoke(http.MethodPut, api.PermissionsPath, admin,
		`{"user":"purchaser@example.test","role":"Model Role","doctype":"Model Target","assigned":true,"read":true,"write":{"allowed":false}}`, 200)
	role := get("User", demoReader)["roles"].([]document.Document)[0]
	if got := []any{role["parent"] == demoReader, role["parenttype"], role["parentfield"]}; !reflect.DeepEqual(got, oracle.RoleRow) {
		t.Fatalf("Has Role parent differs from oracle: %v", got)
	}
	var overrideName string
	if err := db.QueryRowContext(ctx, `SELECT name FROM "tabCustom DocPerm" WHERE parent = $1 AND role = $2`, target, "Model Role").Scan(&overrideName); err != nil {
		t.Fatal(err)
	}
	override := get("Custom DocPerm", overrideName)
	if got := []any{override["parent"] == target, override["parenttype"], override["parentfield"]}; !reflect.DeepEqual(got, oracle.Override) {
		t.Fatalf("Custom DocPerm parent differs from oracle: %v", got)
	}

	const resource = "/api/resource/Model%20Target"
	created := invoke(http.MethodPost, resource, admin, `{"title":"Authorized"}`, 200)
	recordName := created.Data["name"].(string)
	invoke(http.MethodGet, resource+"/"+recordName, buyer, "", 200)
	invoke(http.MethodPut, resource+"/"+recordName, buyer, `{"title":"Denied"}`, 403)
	invoke(http.MethodPut, api.UserPermissionsPath, admin,
		`{"user":"purchaser@example.test","allow":"Model Target","for_value":"`+recordName+`","allowed":true}`, 200)
	var permName string
	if err := db.QueryRowContext(ctx, `SELECT name FROM "tabUser Permission" WHERE "user" = $1`, demoReader).Scan(&permName); err != nil {
		t.Fatal(err)
	}
	perm := get("User Permission", permName)
	if got := map[string]bool{"named": permName != "", "global": fmt.Sprint(perm["apply_to_all_doctypes"]) == "1",
		"user": perm["user"] == demoReader, "value": perm["for_value"] == recordName}; !reflect.DeepEqual(got, oracle.UserRule) {
		t.Fatalf("User Permission differs from oracle: %v (%+v)", got, perm)
	}

	rejected := invoke(http.MethodDelete, resource+"/"+recordName, admin, "", oracle.LinkedDelete.Status)
	if rejected.ErrorType != oracle.LinkedDelete.Error {
		t.Fatalf("deleting a User Permission target returned %q, want %q", rejected.ErrorType, oracle.LinkedDelete.Error)
	}

	syncer, err := schema.NewSynchronizer(site, db)
	if err != nil {
		t.Fatal(err)
	}
	if err := syncer.BootstrapPermissions(ctx); err != nil {
		t.Fatal(err)
	}
	if roles := get("User", demoReader)["roles"].([]document.Document); len(roles) != 1 || roles[0]["name"] != role["name"] {
		t.Fatalf("second model sync changed Has Role row identity: %+v", roles)
	}
	if after := get("Custom DocPerm", overrideName); !reflect.DeepEqual(after, override) {
		t.Fatalf("second model sync changed custom rule: %+v", after)
	}
	if after := get("User Permission", permName); !reflect.DeepEqual(after, perm) {
		t.Fatalf("second model sync changed User Permission: %+v", after)
	}
}
