# Resource updates and deletion

[Evidence index](../../COMPATIBILITY.md)

## Resource updates

The pinned Frappe update path and Emerald agreed on saving an existing
hash-named draft, preserving a higher-level field outside the actor's
write grants, denying a write to another owner's record, and rejecting
a stale update with HTTP 417 and `TimestampMismatchError`. The replay
compares the returned fields and the stored values. Frappe's generated
record ID is normalized to the fixture name for comparison.

Desk sends changed fields and the loaded modification timestamp through
`PUT /api/resource/{doctype}/{name}`. The server locks the row while checking
and saving the draft. This slice covers scalar field updates. Child table
updates, other naming rules, lifecycle hooks and submitted documents have
separate scope.

Replay with `EMERALD_UPDATE_ORACLE` set to the saved capture and
`EMERALD_M3_TEST_DSN` set to a disposable PostgreSQL database.

## Draft record deletion

The comparison against pinned Frappe covers authorized deletion of a regular
hash-named draft, denial for a different owner's draft, and a repeated delete.
Both returned HTTP 202 with `data: "ok"` for the authorized delete, HTTP 403
for denial, and HTTP 404 for the repeated delete. The fixture compares stored
record existence as well as the response.

Emerald locks the row while checking delete permission and deleting it. This
slice covers permanent removal of regular drafts without child tables or
potential inbound links. Frappe's Deleted Document archive, link resolution
and deletion hooks remain outside this slice. Emerald rejects non-drafts and
types with potential inbound links before deleting any row.

Replay with `EMERALD_DELETE_ORACLE` pointing to the saved capture and
`EMERALD_M3_TEST_DSN` pointing to a disposable PostgreSQL database.
