package metadata

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// loadDocTypeSource fetches the registered raw definition from the caller's transaction.
func loadDocTypeSource(ctx context.Context, tx *sql.Tx, name string) ([]byte, error) {
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT "source_json" FROM "tabDocType" WHERE "name" = $1`, name).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %q", ErrUnknownDocType, name)
	}
	if err != nil {
		return nil, fmt.Errorf("load source for %q: %w", name, err)
	}
	return raw, nil
}

// LoadLinkTitle reads the configured display field and label mode for link lookup.
// Callers still check that the field is stored and readable for the actor.
func LoadLinkTitle(ctx context.Context, tx *sql.Tx, name string) (field string, show bool, err error) {
	raw, err := loadDocTypeSource(ctx, tx, name)
	if err != nil {
		return "", false, err
	}
	var settings struct {
		Title string `json:"title_field"`
		Show  int    `json:"show_title_field_in_link"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return "", false, fmt.Errorf("decode Link display settings for %q: %w", name, err)
	}
	return settings.Title, settings.Show != 0, nil
}

// LoadSelectFieldNames returns the custom search fields and the configured
// Link title. The query layer still checks storage and field visibility.
func LoadSelectFieldNames(ctx context.Context, tx *sql.Tx, name string) ([]string, error) {
	raw, err := loadDocTypeSource(ctx, tx, name)
	if err != nil {
		return nil, err
	}
	var settings struct {
		Title  string `json:"title_field"`
		Show   int    `json:"show_title_field_in_link"`
		Search string `json:"search_fields"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, fmt.Errorf("decode Select fields for %q: %w", name, err)
	}
	fields := []string{}
	for _, name := range strings.Split(settings.Search, ",") {
		if name = strings.TrimSpace(name); name != "" {
			fields = append(fields, name)
		}
	}
	if settings.Show != 0 && settings.Title != "" {
		fields = append(fields, settings.Title)
	}
	return fields, nil
}

// UserPermissionExemptFields reads the source metadata flags that exempt
// Links from User Permissions. These flags belong to stored DocType metadata.
func UserPermissionExemptFields(ctx context.Context, tx *sql.Tx, doctype string) (map[string]bool, error) {
	raw, err := loadDocTypeSource(ctx, tx, doctype)
	if err != nil {
		return nil, err
	}
	var source struct {
		Fields []struct {
			Name   string `json:"fieldname"`
			Ignore int    `json:"ignore_user_permissions"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		return nil, fmt.Errorf("decode User Permission metadata for %q: %w", doctype, err)
	}
	fields := make(map[string]bool)
	for _, field := range source.Fields {
		if field.Ignore != 0 {
			fields[field.Name] = true
		}
	}
	return fields, nil
}
