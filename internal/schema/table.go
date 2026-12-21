package schema

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type fieldIndex struct {
	name, column string
}

type columnType struct {
	sqlType     string
	constraints string
}

type column struct {
	name       string
	identifier string
	columnType
}

var (
	// Standard and optional columns follow Frappe's regular PostgreSQL table
	// layout. The type names match PostgreSQL's format_type output.
	defaultColumns = [...]column{
		{"name", `"name"`, columnType{"character varying(140)", " PRIMARY KEY"}},
		{"creation", `"creation"`, columnType{"timestamp(6) without time zone", ""}},
		{"modified", `"modified"`, columnType{"timestamp(6) without time zone", ""}},
		{"modified_by", `"modified_by"`, columnType{"character varying(140)", ""}},
		{"owner", `"owner"`, columnType{"character varying(140)", ""}},
		{"docstatus", `"docstatus"`, columnType{"smallint", " NOT NULL DEFAULT '0'"}},
		{"idx", `"idx"`, columnType{"bigint", " NOT NULL DEFAULT '0'"}},
		{"_user_tags", `"_user_tags"`, columnType{"text", ""}},
		{"_comments", `"_comments"`, columnType{"text", ""}},
		{"_assign", `"_assign"`, columnType{"text", ""}},
		{"_liked_by", `"_liked_by"`, columnType{"text", ""}},
	}
	columnTypes = map[string]columnType{
		"Data":       {"character varying(140)", ""},
		"Link":       {"character varying(140)", ""},
		"Select":     {"character varying(140)", ""},
		"Text":       {"text", ""},
		"Small Text": {"text", ""},
		"Long Text":  {"text", ""},
		"Date":       {"date", ""},
		"JSON":       {"json", ""},
		"Int":        {"integer", " NOT NULL DEFAULT 0"},
		"Check":      {"smallint", " NOT NULL DEFAULT 0"},
		"Currency":   {"numeric(21,9)", " NOT NULL DEFAULT 0.0"},
	}
)

// sql renders the quoted column identifier, PostgreSQL type, and allowed constraints.
func (col column) sql() string {
	return col.identifier + " " + col.sqlType + col.constraints
}

// syncTable creates a new table or applies supported additive changes to an existing one.
func syncTable(ctx context.Context, tx *sql.Tx, def definition, exists bool) error {
	if !exists {
		parts := make([]string, 0, len(def.columns))
		for _, col := range def.columns {
			parts = append(parts, col.sql())
		}
		// CREATE TABLE deliberately fails if an unrelated relation already
		// owns this name. Only an existing catalog entry authorizes an ALTER.
		if _, err := tx.ExecContext(ctx, "CREATE TABLE "+def.table+" ("+strings.Join(parts, ", ")+")"); err != nil {
			return err
		}
		return syncFieldIndexes(ctx, tx, def)
	}

	current, err := tableColumns(ctx, tx, def.table)
	if err != nil {
		return err
	}
	var additions []string
	for i, col := range def.columns {
		actual, found := current[col.name]
		if !found && i >= len(defaultColumns) {
			additions = append(additions, "ADD COLUMN "+col.sql())
		} else if !found || actual != col.sqlType {
			return fmt.Errorf("%w: column %q has type %q, expected %q", ErrUnsupportedSchema, col.name, actual, col.sqlType)
		}
	}
	if len(additions) > 0 {
		// Columns omitted by the definition remain on disk, as in Frappe's
		// model sync. Replacing the field metadata controls their visibility.
		if _, err := tx.ExecContext(ctx, "ALTER TABLE "+def.table+" "+strings.Join(additions, ", ")); err != nil {
			return err
		}
	}
	return syncFieldIndexes(ctx, tx, def)
}

// syncFieldIndexes ensures the indexes declared by validated DocField metadata exist.
func syncFieldIndexes(ctx context.Context, tx *sql.Tx, def definition) error {
	for _, index := range def.indexes {
		if _, err := tx.ExecContext(ctx, "CREATE INDEX IF NOT EXISTS "+index.name+" ON "+def.table+" ("+index.column+")"); err != nil {
			return fmt.Errorf("synchronize index %s: %w", index.name, err)
		}
	}
	return nil
}

// tableColumns reads the existing PostgreSQL column types to check an additive sync.
func tableColumns(ctx context.Context, tx *sql.Tx, table string) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT attname, pg_catalog.format_type(atttypid, atttypmod)
FROM pg_catalog.pg_attribute
WHERE attrelid = pg_catalog.to_regclass($1) AND attnum > 0 AND NOT attisdropped`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := make(map[string]string)
	for rows.Next() {
		var name, columnType string
		if err := rows.Scan(&name, &columnType); err != nil {
			return nil, err
		}
		columns[name] = columnType
	}
	return columns, rows.Err()
}
