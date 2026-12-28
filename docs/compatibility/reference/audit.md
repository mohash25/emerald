# Cross-domain parity audit

[Evidence index](../../COMPATIBILITY.md)

The audit traced the implemented metadata, schema, document, API, Desk,
session, permission and realtime layers to the pinned Frappe owners in
[SOURCE_MAP](../../SOURCE_MAP.md#implemented-emerald-entry-points). Site binding
is now established before dispatch. Document readers and writers, form
metadata readers, model sync, permission administration and sessions
open their operations against the selected service's database. Policy
callbacks still receive the site from the owner of their transaction.
Two-site HTTP and session fixtures check isolation at those boundaries.

The native Desk ordering probe configured `title ASC` and observed the
first two pages in that order. Explicit descending order reversed the
first result. Emerald Desk uses the configured sort, and the server
quotes validated sort fields and checks field visibility before ordering.
The same probe confirmed that a form bundle repeats child metadata for
each referring Table field. Emerald preserves that bundle order and
reuses the child metadata inside the transaction. Replay with
`EMERALD_DESK_ORDER_ORACLE` and `EMERALD_M3_DEMO_DSN`.

The naming probe verified the ten-character clock-prefixed base32hex
format for Frappe's `hash` rule without a trace ID. Emerald uses that
format for document and DocShare names. Request trace IDs and naming
series have separate scope.

The native Redis probe observed `doc_update` followed by `list_update`
for committed create, update and delete operations, with no events
before commit or after rollback. Emerald now publishes from the document
write lifecycle. The Redis replay checks the event sequence and Chrome
checks that the shared recipient's list refreshes. Add
`EMERALD_LIFECYCLE_ORACLE` to the stored-write replay environment.

The approved response and protected-input boundaries documented under
[Stored write permissions](../permissions/roles.md#stored-write-permissions) and
[Field permission levels](../permissions/roles.md#field-permission-levels) still apply. The
remaining framework capabilities and partially covered contracts stay
open in [PLAN](../../PLAN.md#release-gates-in-dependency-order).
