# Forms and DocType authoring

[Evidence index](../../COMPATIBILITY.md)

## Emerald Desk generated forms

The demo serves its embedded HTML, CSS and JavaScript at `/desk`. The two
demo DocTypes use the same renderer with ordered metadata from the site
catalog. The browser creates records through the resource API and opens
them at a durable URL. The server authorizes reads and writes and filters the
fields returned to the browser.

A local Chrome run built and ran the demo with the reference checkout,
installation and assets hidden. It covered sign-in and sign-out, form fields
and the Select default, rejected input, creating and reopening both records,
lossless currency and JSON display, and denial for a different record owner.
HTTP requests from the page stayed on the demo origin. PostgreSQL integration
tests replayed the existing pinned Frappe session, metadata and resource
observations. Those replays establish API evidence for the covered cases.
The browser run exercised Emerald's own UI.

## Custom DocType authoring

The pinned Frappe resource endpoint created a custom, regular, hash-named
DocType. Its form metadata became available immediately, and the new table
accepted a document that could be reopened. Emerald matched the covered
identity properties, field order and options, the Select default, and statuses
and error types for denied authoring, repeated fields and duplicate DocTypes.
The fixtures normalize absent options to an empty string and compare public
properties independently of generated names. Emerald's PostgreSQL integration
test also forced a catalog constraint failure after DDL and checked that both
metadata and the new table were rolled back.

Chrome exercised the Emerald editor, including rejection of repeated fields,
appearance in the DocType sidebar, opening the generated form, saving a record
and reopening it. The isolated build and server had the Frappe reference files
hidden. The sidebar uses an Emerald method that applies the site's form access
policy. Module creation, role customization and editing existing DocTypes are
outside the covered authoring contract.

Set `EMERALD_M5_AUTHOR_OBSERVATIONS` to the saved native JSON alongside
`EMERALD_M3_DEMO_DSN` to replay the covered authoring comparison.
