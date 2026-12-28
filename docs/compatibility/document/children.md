# Child table writes

[Evidence index](../../COMPATIBILITY.md)

The native oracle ran pinned Frappe
`8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` with an isolated parent and child
DocType. The observations follow `Document.update_children` and
`Document.update_child_table` in `frappe/model/document.py`. The parent
save retained existing row IDs, reset `idx` from the submitted order,
inserted new rows and deleted omitted rows. A missing mandatory child
value returned HTTP 417 with `MandatoryError` and left the saved record
unchanged.

The PostgreSQL differential test compared the row values, order, parent
field and validation response with that capture. Generated IDs and
DocType names were mapped across runtimes. The test also checked stable
row IDs, rollback of the parent timestamp and child edits, rejection of a
row ID from another parent, owner enforcement and denial of standalone
child reads. Chrome exercised create, edit, reorder, removal and reload
through Desk. The form gets child field definitions in the metadata
bundle authorized for its parent.

This slice supports one level of regular `Table` fields on draft records.
Import the child DocType before the parent. Child types use generated
names, and their rows are managed through the parent. Nested tables,
`Table MultiSelect`, authoring child DocTypes in Desk and deleting a
parent with child tables are outside this slice.

## Child DocType authoring

The next slice adds interactive authoring through the existing custom
DocType resource endpoint. The pinned Frappe API accepted a custom
`istable=1` definition with no permission rows and no explicit naming
rule. A regular parent accepted a `Table` field targeting that definition
and rejected a regular DocType as the target with HTTP 417
`ValidationError`. Emerald's PostgreSQL integration test matched those
observations. The authoring picker lists eligible child DocTypes from
the current site's catalog after checking the site's authoring policy.

Chrome verified the full path from **New DocType** with **Is Child Table**
enabled through creating a parent with a **Table** field, entering a
child row in the generated form, and reopening the saved record. This
extends the previous import-only authoring scope to new custom DocTypes.
Set `EMERALD_CHILD_AUTHOR_ORACLE` with the disposable demo DSN and
`EMERALD_CHILD_ORACLE` to replay the authoring cases.
