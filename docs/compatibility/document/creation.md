# Document creation

[Evidence index](../../COMPATIBILITY.md)

## M3 local DocType create and read

In an isolated clone of the native reference site, Frappe v16 at
`8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` imported the Demo Task definition
and served the v1 resource create and read through its WSGI application.
The Emerald demo integration test compares the saved HTTP statuses, the
doctype, title, completed and estimate values, the generated name length,
and the 417 `MandatoryError` for a missing title. Generated identifiers
and system timestamps are excluded from exact value comparison.

The first terminal demo used a loopback listener, a demo bearer token, and
a create route scoped to Demo Task and three input fields. The test
also verifies exact decimals, rejection of forged owner fields, and that
failed requests create no rows. A compiled-process smoke test created a
record over HTTP, restarted the process against the same database and
read the same record. Set `EMERALD_M3_DEMO_DSN` to a fresh database and
`EMERALD_M3_DEMO_OBSERVATIONS` to the saved native JSON to replay the
differential check with `go test -v ./cmd/emerald-demo`.

## M3 metadata-driven resource creation

The current v1 POST path follows the bounded create sequence in pinned
`frappe/api/v1.py` and `frappe/model/document.py`. It checks the injected
create permission and field grants, validates supported fields, applies the
first Select option and column defaults, and inserts with server-controlled
identity and owner. The response is filtered through the read policy. A
creator without read access receives the new document identity.

The native Frappe probe imported `Demo Note` and exercised POST and GET. The
Go test matched status, name length, subject, Select default, integer
default, date, and target DocType. It also matched HTTP 417 for missing
subject and invalid Select values. Generated identity values and timestamps
are excluded. A separate integration case checked denial without a create
grant, a level-one write grant, the identity-only response, and denial of
subsequent reads. A compiled demo served both DocTypes on loopback using the
same POST and GET handlers.

The slice covers regular, hash-named records and the supported scalar and
JSON fields. User defaults, other naming rules, child rows, controller hooks,
full Frappe permissions, and exact field-validation behavior outside the
covered cases remain open. Set `EMERALD_M3_DEMO_DSN` to a fresh database and
`EMERALD_M3_CREATE_OBSERVATIONS` to the saved Demo Note response to replay
the comparison with `go test -v ./cmd/emerald-demo`.
