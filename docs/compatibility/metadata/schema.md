# M3 regular DocType schema sync

[Evidence index](../../COMPATIBILITY.md)

The pinned Frappe model sync imports DocType JSON in `frappe/model/sync.py`.
The DocType update hook calls the PostgreSQL table synchronizer, which creates
the regular table or adds requested columns. Emerald uses the same
`tab<DocType>` table naming and Frappe column definitions for its supported
fields. Its first slice owns a small metadata catalog and commits its
metadata and DDL together. App discovery, the migration lifecycle, native
catalog migration, child and Single DocTypes, and column type or constraint
changes are outside this slice.

The isolated native PostgreSQL oracle at
`8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` created `Demo Task` from the test
definition as a custom DocType. It preserved an inserted row across a repeat
save and the addition of `due_date`. Emerald compared the full initial and
updated signatures for column names, PostgreSQL types, nullability and default
expressions. This comparison does not cover the internal metadata catalog
or the transaction boundaries used by Frappe.

The Go test also exercises concurrent initial import, rollback after a
metadata error, rejection of an incompatible type change, and a Gin read
of the generated DocType. It inserts the fixture record with parameterized
SQL and checks field filtering and exact decimal serialization. Set
`EMERALD_M3_SCHEMA_DSN` to a fresh disposable database and run
`go test -v ./internal/schema`. Set `EMERALD_M3_SCHEMA_OBSERVATIONS` to the
saved oracle JSON to compare column signatures.

A follow-up native probe exercised options beyond this slice. Child DocTypes
added the three parent columns, Singles used shared storage, and a built-in
virtual DocType had no physical table. Custom virtual DocType creation was
rejected. A tree added its parent link and nested-set fields, and track-seen
added `_seen`. UUID and autoincrement produced `uuid` and `bigint` name
columns, respectively.

The probe observed unique and search indexes, explicit nullability and
defaults, a Data field with length 24 stored as `varchar(64)`, and a
Currency field stored as `numeric(18,4)`. Layout and virtual fields appeared
in metadata without columns. Frappe rejected an invalid Select value on
insert. Its isolated field filter removed a level-one field and masked a
Data value as `XXXXXXXX` for Guest. This mask probe did not establish Guest
record access. Emerald omits masked fields. The additional observations are
saved in `.cache/m3-schema-options-observations.json`.
