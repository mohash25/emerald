# Desk form metadata

[Evidence index](../../COMPATIBILITY.md)

Pinned Desk requests `GET /api/method/frappe.desk.form.load.getdoctype` with
`doctype` and `with_parent=1`. Emerald serves the regular DocType bundle from
site-scoped synchronized JSON. It respects the imported `field_order`, adds
stable field and permission identities, and returns empty user settings as
the JSON string `"{}"`. A per-site policy authorizes access to form metadata.
The response includes passive field metadata. Source script and asset
properties remain in the raw catalog, and labels and descriptions are
escaped for the HTML sinks used by pinned Desk.

The pinned Frappe v16 oracle imported Demo Task and Demo Note with
`frappe.modules.import_file.import_doc` in an isolated site copy. The
integration test matches the supported `docs` properties, ordered field
identities, permission row properties, empty user settings and HTTP
statuses for both forms, an absent DocType and an anonymous request. It
normalizes generated child names and the oracle's custom installation flag.
Other response keys, effective customizations, parent/child bundles,
persisted settings and Desk assets are outside this comparison. A compiled
loopback demo also returned the expected field order for both forms.

Set `EMERALD_M3_DEMO_DSN` to a fresh database and
`EMERALD_M5_FORM_META_OBSERVATIONS` to the saved native JSON to replay the
comparison with `go test -v ./cmd/emerald-demo`.
