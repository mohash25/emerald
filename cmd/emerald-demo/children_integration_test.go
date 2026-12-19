package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestChildTablesOracle(t *testing.T) {
	dsn, capture := os.Getenv("EMERALD_M3_DEMO_DSN"), os.Getenv("EMERALD_CHILD_ORACLE")
	if dsn == "" || capture == "" {
		t.Skip("set the disposable demo DSN and child table oracle capture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var definitions [][]byte
	for _, name := range []string{"demo_line", "demo_order"} {
		data, err := os.ReadFile(filepath.Join("..", "..", definitionRoot, name, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		definitions = append(definitions, data)
	}
	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Created []map[string]any
		Updated []map[string]any
		Invalid struct {
			Status int
			Error  string
		}
		Stored struct {
			Title string
			Lines []map[string]any
		}
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	if err := decoder.Decode(&oracle); err != nil {
		t.Fatal(err)
	}
	const token = "child-table-oracle"
	const base = "http://127.0.0.1/api/resource/"
	router, err := newDemo(ctx, db, "127.0.0.1", token, nil, definitions...)
	if err != nil {
		t.Fatal(err)
	}

	order := func(method, name, payload string) (demoReply, int) {
		return requestDemo(t, ctx, router, method, base+"Demo%20Order"+name, token, payload)
	}
	rows := func(reply demoReply) []map[string]any {
		t.Helper()
		raw, ok := reply.Data["lines"].([]any)
		if !ok {
			t.Fatalf("response missing child rows: %+v", reply)
		}
		actual := make([]map[string]any, len(raw))
		for i, value := range raw {
			actual[i] = value.(map[string]any)
		}
		return actual
	}
	assertRows := func(reply demoReply, expected []map[string]any) {
		t.Helper()
		actual := rows(reply)
		if len(actual) != len(expected) {
			t.Fatalf("got %d rows, want %d", len(actual), len(expected))
		}
		for i, want := range expected {
			got := maps.Clone(actual[i])
			for key := range got {
				if _, present := want[key]; !present {
					delete(got, key)
				}
			}
			if !reflect.DeepEqual(got, want) || actual[i]["parent"] != reply.Data["name"] ||
				actual[i]["parenttype"] != "Demo Order" || actual[i]["doctype"] != "Demo Line" {
				t.Fatalf("row %d = %+v, oracle %+v", i, actual[i], want)
			}
		}
	}
	create, status := order(http.MethodPost, "", `{"title":"Order","lines":[{"item":"Alpha"},{"item":"Bravo"},{"item":"Remove"}]}`)
	if status != 200 {
		t.Fatalf("create returned %d: %+v", status, create)
	}
	assertRows(create, oracle.Created)
	name := create.Data["name"].(string)
	original := rows(create)
	first, second := original[0]["name"].(string), original[1]["name"].(string)
	revised, status := order(http.MethodPut, "/"+name,
		`{"title":"Revised","lines":[{"name":"`+second+`","item":"Changed"},{"name":"`+first+`","item":"Alpha"},{"item":"New"}]}`)
	if status != 200 {
		t.Fatalf("update returned %d: %+v", status, revised)
	}
	assertRows(revised, oracle.Updated)
	final := rows(revised)
	if final[0]["name"] != second || final[1]["name"] != first {
		t.Fatal("retained child rows changed identity")
	}
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM "tabDemo Line" WHERE name=$1)`, original[2]["name"]).Scan(&exists); err != nil || exists {
		t.Fatalf("omitted child still exists: %v (%v)", exists, err)
	}

	invalid, status := order(http.MethodPut, "/"+name,
		`{"title":"Invalid","lines":[{"name":"`+second+`","item":"Temporary"},{"item":""}]}`)
	if status != oracle.Invalid.Status || invalid.ErrorType != oracle.Invalid.Error {
		t.Fatalf("invalid child save returned %d: %+v", status, invalid)
	}
	foreign, status := order(http.MethodPost, "", `{"title":"Other order","lines":[{"item":"Other row"}]}`)
	if status != 200 {
		t.Fatalf("create other order returned %d: %+v", status, foreign)
	}
	foreignRow := rows(foreign)[0]["name"].(string)
	_, status = order(http.MethodPut, "/"+name, `{"title":"Invalid","lines":[{"name":"`+foreignRow+`","item":"Stolen"}]}`)
	if status != 400 {
		t.Fatalf("cross-parent row update returned HTTP %d", status)
	}
	reopened, status := order(http.MethodGet, "/"+name, "")
	if status != 200 || reopened.Data["title"] != oracle.Stored.Title || reopened.Data["modified"] != revised.Data["modified"] {
		t.Fatalf("parent did not roll back: HTTP %d %+v", status, reopened)
	}
	assertRows(reopened, oracle.Stored.Lines)
	foreignParent := foreign.Data["name"].(string)
	if _, err := db.ExecContext(ctx, `UPDATE "tabDemo Order" SET owner='other@example.test' WHERE name=$1`, foreignParent); err != nil {
		t.Fatal(err)
	}
	_, status = order(http.MethodPut, "/"+foreignParent, `{"lines":[]}`)
	if status != 403 {
		t.Fatalf("write against another owner's parent returned HTTP %d", status)
	}
	_, status = requestDemo(t, ctx, router, http.MethodGet, base+"Demo%20Line/"+first, token, "")
	if status != 403 {
		t.Fatalf("direct child read returned HTTP %d", status)
	}
}
