package schema

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"emerald/internal/metadata"
)

// initializeSingle inserts the initial tabSingles rows for a newly initialized
// Single. Existing rows belong to the site and are never replaced by a sync.
func initializeSingle(ctx context.Context, tx *sql.Tx, def definition) error {
	if !def.single {
		return nil
	}
	var initialized bool
	if err := tx.QueryRowContext(ctx, `
SELECT EXISTS (SELECT 1 FROM "tabSingles" WHERE "doctype" = $1)`, def.name).Scan(&initialized); err != nil {
		return fmt.Errorf("check Single initialization: %w", err)
	}
	if initialized {
		return nil
	}

	now := time.Now().UTC()
	standard := []struct {
		field string
		value any
	}{
		{"name", def.name},
		{"owner", "Administrator"},
		{"creation", nil},
		{"modified", now.Format("2006-01-02 15:04:05.000000")},
		{"modified_by", "Administrator"},
		{"docstatus", "0"},
		{"idx", "0"},
	}
	for _, row := range standard {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO "tabSingles" ("doctype", "field", "value") VALUES ($1, $2, $3)
`, def.name, row.field, row.value); err != nil {
			return fmt.Errorf("initialize Single field %q: %w", row.field, err)
		}
	}
	for _, field := range def.fields {
		if !field.IsDataField() || field.Virtual {
			continue
		}
		value, err := metadata.SingleStoredDefault(field, def.titleField, "Administrator", now)
		if err != nil {
			return fmt.Errorf("resolve Single default for %q: %w", field.Name, err)
		}
		var stored any
		if value != nil {
			stored = *value
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO "tabSingles" ("doctype", "field", "value") VALUES ($1, $2, $3)
`, def.name, field.Name, stored); err != nil {
			return fmt.Errorf("initialize Single field %q: %w", field.Name, err)
		}
	}
	return nil
}
