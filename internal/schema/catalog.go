package schema

import (
	"context"
	"database/sql"
)

// The bootstrap catalog has the columns read by metadata.LoadDocType. The
// complete encoded source keeps definition properties beyond that read model.
const createCatalog = `
CREATE TABLE IF NOT EXISTS "tabDocType" (
	"name" character varying(140) PRIMARY KEY,
	"istable" smallint NOT NULL DEFAULT 0,
	"is_virtual" smallint NOT NULL DEFAULT 0,
	"issingle" smallint NOT NULL DEFAULT 0,
	"source_json" json NOT NULL
);
CREATE TABLE IF NOT EXISTS "tabSingles" (
	"doctype" character varying(255),
	"field" character varying(255),
	"value" text
);
CREATE INDEX IF NOT EXISTS "tabSingles_doctype_field_index" ON "tabSingles" ("doctype", "field");
CREATE TABLE IF NOT EXISTS "tabDocField" (
	"parent" character varying(140) NOT NULL REFERENCES "tabDocType" ("name"),
	"parenttype" character varying(140) NOT NULL,
	"parentfield" character varying(140) NOT NULL,
	"idx" bigint NOT NULL,
	"fieldname" character varying(140) NOT NULL,
	"fieldtype" character varying(140) NOT NULL,
	"options" text,
	"permlevel" integer NOT NULL,
	"is_virtual" smallint NOT NULL DEFAULT 0,
	"mask" smallint NOT NULL,
	PRIMARY KEY ("parent", "parenttype", "parentfield", "fieldname")
)`

// storeDefinition saves the DocType source and its materialized field rows in the schema transaction.
func storeDefinition(ctx context.Context, tx *sql.Tx, def definition) error {
	childFlag := 0
	if def.child {
		childFlag = 1
	}
	singleFlag := 0
	if def.single {
		singleFlag = 1
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO "tabDocType" ("name", "source_json", "istable", "issingle") VALUES ($1, $2::json, $3, $4)
ON CONFLICT ("name") DO UPDATE SET "source_json" = EXCLUDED."source_json",
    "istable" = EXCLUDED."istable", "issingle" = EXCLUDED."issingle"`, def.name, def.source, childFlag, singleFlag); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
DELETE FROM "tabDocField"
WHERE "parent" = $1 AND "parenttype" = 'DocType' AND "parentfield" = 'fields'`, def.name); err != nil {
		return err
	}
	for i, field := range def.fields {
		mask := 0
		if field.Masked {
			mask = 1
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO "tabDocField"
	("parent", "parenttype", "parentfield", "idx", "fieldname", "fieldtype", "options", "permlevel", "mask")
VALUES ($1, 'DocType', 'fields', $2, $3, $4, $5, $6, $7)`, def.name, i+1,
			field.Name, field.Type, field.Options, field.PermLevel, mask); err != nil {
			return err
		}
	}
	return nil
}
