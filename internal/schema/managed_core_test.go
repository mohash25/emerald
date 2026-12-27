package schema

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"emerald/internal/document"

	"emerald/internal/core"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestManagedCoreDefinitionsAreEmbeddedAndSupported validates the embedded Core payloads.
func TestManagedCoreDefinitionsAreEmbeddedAndSupported(t *testing.T) {
	definitions, languages, err := core.ManagedCoreDefinitions()
	if err != nil {
		t.Fatal(err)
	}
	if len(definitions) != 2 || len(languages) == 0 {
		t.Fatalf("managed Core payloads: definitions=%d languages=%d", len(definitions), len(languages))
	}
	for _, source := range definitions {
		if _, err := parseDocTypeDefinition(source, true); err != nil {
			t.Fatalf("parse embedded Core definition: %v", err)
		}
	}
	settings, err := parseDocTypeDefinition(definitions[1], true)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.single || settings.name != "System Settings" {
		t.Fatalf("settings shape: %+v", settings)
	}
	var source struct {
		Fields []struct {
			Name     string `json:"fieldname"`
			Type     string `json:"fieldtype"`
			Options  string `json:"options"`
			ReadOnly int    `json:"read_only"`
			Required int    `json:"reqd"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(definitions[1], &source); err != nil {
		t.Fatal(err)
	}
	var timezoneOptions string
	var validTimeZone, languageCode bool
	for _, field := range source.Fields {
		if field.Name == "time_zone" {
			timezoneOptions = field.Options
			validTimeZone = field.ReadOnly == 1 && field.Required == 1
		}
		if field.Name == "language" {
			languageCode = field.Type == "Link" && field.Options == "Language" && field.Required == 1
		}
	}
	if timezoneOptions != "" || !validTimeZone || !languageCode {
		t.Fatalf("locale field metadata: timezone options=%q valid time_zone=%t language link=%t", timezoneOptions, validTimeZone, languageCode)
	}
}

// TestManagedCoreSingleLinkSearch checks Language suggestions from System Settings on PostgreSQL.
func TestManagedCoreSingleLinkSearch(t *testing.T) {
	dsn := os.Getenv("EMERALD_M3_SCHEMA_DSN")
	if dsn == "" {
		t.Skip("set EMERALD_M3_SCHEMA_DSN to a fresh disposable PostgreSQL database")
	}
	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	syncer, err := NewSynchronizer("managed-core.test", db)
	if err != nil {
		t.Fatal(err)
	}
	if err := syncer.BootstrapManagedCore(ctx); err != nil {
		t.Fatal(err)
	}
	readPolicy := func(context.Context, *sql.Tx, string, string, document.Document) (document.ReadAccess, error) {
		return document.ReadAccess{Allowed: true}, nil
	}
	reader, err := document.NewReader("managed-core.test", db, readPolicy, nil)
	if err != nil {
		t.Fatal(err)
	}
	allow := func(context.Context, *sql.Tx, string, string, string) (document.ListAccess, error) {
		return document.ListAccess{Allowed: true}, nil
	}
	got, err := reader.SearchLinks(ctx, "Administrator", "System Settings", "language", "Language", "en", 20, 0, allow)
	if err != nil {
		t.Fatal(err)
	}
	want := []document.LinkMatch{
		{Value: "en", Label: "English", Description: "en"},
		{Value: "sv", Label: "Svenska", Description: "sv"},
	}
	if len(got) != len(want) {
		t.Fatalf("Language suggestions for en: %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Language suggestions for en: got %#v, want %#v", got, want)
		}
	}
	deny := func(context.Context, *sql.Tx, string, string, string) (document.ListAccess, error) {
		return document.ListAccess{}, nil
	}
	if _, err := reader.SearchLinks(ctx, "Administrator", "System Settings", "language", "Language", "en", 20, 0, deny); !errors.Is(err, document.ErrPermissionDenied) {
		t.Fatalf("denied Language list access: %v", err)
	}
}
