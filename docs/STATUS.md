# Handoff

## Current state

Gate 1 remains active. Managed sessions now support idle expiry and
refresh. See [verified behavior](COMPATIBILITY.md#browser-idle-expiry-and-session-cache-observations).
The [System Settings plan](PLAN.md#gate-1-system-settings-and-authentication-policies)
and [Single DocType evidence](COMPATIBILITY.md#system-settings-single-and-authentication-policies)
cover scalar Single storage, initialization, typed reads, locked reads and
permission filtering. This slice keeps list and mutation paths unavailable.
Administration and configurable authentication policies remain open. Consult
[the roadmap](PLAN.md#release-gates-in-dependency-order) before choosing the
next slice.

Follow the [agent workflow](AGENT_WORKFLOW.md) for complexity selection,
explicit model and effort approval, sequential implementation, local usage
measurement and candidate-specific commit approval.

## History

M1-A was committed as `0e25ce9` after nine black-box tests, offline lock
validation and live read-only Docker preflight passed with Compose 5.0.0 on
linux/amd64. The Docker oracle still needs startup validation.

The user accepted D0 for native reference setup and approved M1-B with
the installed bare-metal Python environment and pinned Frappe source. The native
lifecycle and two-site fixture are in tools/reference.py and tools/reference_fixture.
Both sites passed native acceptance before and after a full reset. The reset
rotated all five credentials, and the reference services stopped cleanly after
the checks. See reference/README.md for commands and docs/COMPATIBILITY.md for
the observed runtime. M1-B was committed as `42270c5`.

M1-C is the standalone `tools/refcheck/` Go module. Formatting, tests and vet
passed, and the pinned Go toolchain built the checker. Two native Frappe ping
captures matched, and the checker reported a deliberate status mismatch.
M1-C was committed as `447cf25`.

The first M2 slice adds the root Emerald Go module and `internal/metadata`.
The raw DocType reader and writer round-tripped the pinned Frappe ToDo definition
and preserved its distinct field orders. Tests also checked unknown properties,
missing and null values, and exact numbers. DocType errors identify the operation
and JSON location and preserve their causes for callers. The first M2 slice was
committed as `9622455`.

The first M3 slice follows the Frappe ORM for named document reads in
`internal/document`. `GetDoc` resolves stored metadata at read time and loads the
parent and ordered child documents in one site transaction. `Read` checks the
record through an injected policy and filters parent and child fields by
permission level. The PostgreSQL tests matched the saved ToDo outcomes. A live
Frappe comparison on the native reference site matched User child loading and
field filtering. The reader was committed as `17623e5`. See COMPATIBILITY
for scope and comparison details.

See [Internal Go packages](../internal/README.md) for the layout. DocType
JSON and site metadata live in `internal/metadata`. PostgreSQL row decoding
and identifier quoting live in `internal/database/postgres`.

The M3 resource read adapter is in `internal/api`. It exposes the named
resource through an HTTP handler and receives trusted request scope from the
web layer. The PostgreSQL integration test replayed the saved Frappe ToDo
observations at the HTTP boundary. The adapter was committed as `83e871c`.

The Gin v1.12.0 server constructor in `internal/web` mounts the named resource
handler, selects configured sites by HTTP host and calls a site-scoped
authenticator. The integration fixture uses separate PostgreSQL databases
with the same ToDo name and different data. The Gin wiring was committed as
`5e5a99d`. Production configuration loading, server startup and session and
token authentication remain open.

The M3 schema synchronizer in `internal/schema` imports regular DocType JSON
into an Emerald site catalog and creates or adds supported PostgreSQL columns.
The `Demo Task` integration fixture generated its schema from JSON, inserted a
test record, re-synced, and retrieved the record through Gin. A live pinned
Frappe probe matched the column signatures before and after the additive sync.
The schema slice was committed as `3c877b2`.

The `cmd/emerald-demo` command imports the DocType at startup, creates a
Demo Task over HTTP and reads it through the site-bound resource handler.
The compiled loopback server returned the same record after a restart.
The runnable demo was committed as `4bbfbe9`.

The M3 metadata-driven creator in `internal/document` is mounted on the generic
resource POST route. The terminal demo imports both `Demo Task` and `Demo Note`
from JSON and serves both using the same route and field handling. The native
comparison matched Demo Note create and read responses and the mandatory and
invalid Select errors. The creator was committed as `6ca4e09`. Run instructions
are in the [README](../README.md).

The Desk metadata method loads synchronized regular DocTypes for an
authenticated actor through the site catalog. The demo returns usable
bundles for Demo Task and Demo Note with the imported form order.
The native Frappe comparison matched the supported response properties
and missing-DocType and guest statuses. Desk metadata was committed as
`2cf65b9`.

The loopback demo accepts Frappe-shaped login and logout and checks CSRF
tokens on cookie-authenticated writes. Session state is stored in each
site's PostgreSQL database. A compiled-process check resumed the same
session after restart and verified that logout in one process revokes it
for another. The PostgreSQL session slice was committed as `deea8b1`.
Production credential validation remains open.

The Emerald-owned Desk specification was committed as `dc18a2c`. The
generated-forms slice was committed as `4c590ed`.

The authoring slice adds **New DocType** to the loopback Desk. The saved
DocType appears in the site sidebar and opens in the same form renderer as
the imported demo types. The frontend lives in [internal/desk](../internal/desk)
with workspace, record form and DocType editor modules. Native comparison,
PostgreSQL rollback checks and Chrome passed for the covered authoring cases.
See [README](../README.md#run-the-local-doctype-demo) for startup and
[COMPATIBILITY](COMPATIBILITY.md#custom-doctype-authoring) for comparison scope.

Desk opens a paginated record list from the DocType sidebar. **New record**
opens the create form, and each list entry opens the existing record view.
The separate list policy applies ownership and field access before pagination.
See [COMPATIBILITY](COMPATIBILITY.md#resource-lists) for the oracle comparison.
The [document operations guide](../internal/README.md#document-operations)
links each user action to its Go entry point. The list reader delegates SQL
assembly to its page query helper.

Desk now opens an edit form for regular draft records. The save uses the
record's modification timestamp to reject stale edits, then reopens the same
record. See [COMPATIBILITY](COMPATIBILITY.md#resource-updates) for the pinned
Frappe comparison.

The draft editing slice was committed as `7262942`. Desk also offers confirmed
deletion for regular drafts and returns to the DocType list after success.
See [COMPATIBILITY](COMPATIBILITY.md#draft-record-deletion) for the comparison
and the supported deletion scope.

M5 passed a single-session browser run from sign-in and DocType authoring
through record creation, listing, editing and reopening. The run also
checked required-field validation, a stale save and cross-owner read denial.
The build and server ran with Frappe hidden. Saved oracle cases passed in
the Go suite for the supported contracts. The list now displays labeled
columns and a primary **New record** action.

The M5 workflow and list refinements were committed as `fa257ca`. The first
realtime slice is defined in [PLAN](PLAN.md#first-realtime-slice). The native
oracle confirmed site-scoped Redis event publication after commit and
suppression on rollback. Emerald now integrates the approved Node.js
Socket.IO sidecar through its shared site router. The loopback demo
exercises the same framework routes. The browser check covered clean
refresh and preservation of a dirty form after a conflicting update.

Committed document updates now pass through Redis Pub/Sub. The same-site
browser test worked across two Socket.IO sidecars with a separate-site
fixture. Rejected saves and revoked sessions produced no eligible delivery.
The database write still succeeded during a Redis outage.

The Redis document-event slice was committed as `cc6740a`. The live list
slice adds post-commit notifications for create, save and delete. Chrome
verified that the current page refreshed across sidecars. See
[COMPATIBILITY](COMPATIBILITY.md#realtime-list-updates) for oracle and
permission coverage.

Live list updates were committed as `52bbab1`. The first M4 slice adds
child table editing. Desk can add, edit, reorder and remove rows on a
parent such as the imported `Demo Order`. The parent and its rows save
in one site transaction. The pinned Frappe replay and a Chrome create,
edit and reload workflow passed. See
[COMPATIBILITY](COMPATIBILITY.md#child-table-writes) for the supported scope.

Child-row editing was committed as `258ab04`. Desk's New DocType editor
now creates child DocTypes and lets authors select them as Table field
targets on a new parent. Chrome verified creating both definitions,
saving a parent with a child row, and reopening it. The authoring API
matched the pinned Frappe oracle for the covered cases.

Desk child DocType authoring was committed as `5660dcd`. The next M4
slice adds [static Link fields](PLAN.md#m4-static-link-fields) to regular
draft forms. Chrome verified authoring, title search, selection, saving,
reopening and following a Link. See
[COMPATIBILITY](COMPATIBILITY.md#static-link-fields) for the oracle and
two-site PostgreSQL checks.

Static Link fields were committed as `41067c3`. Desk now supports these
fields in child rows. It uses the child DocType for lookup and validates
the parent and its rows before committing the save. See
[COMPATIBILITY](COMPATIBILITY.md#link-fields-in-child-rows) for the
pinned oracle, two-site PostgreSQL comparison and browser check.

Child-row Link support was committed as `afbb5bf`. The first authorization
slice adds a site-bound engine and Desk role administration for Read and
Select. It supplies named read, list, form and Link lookup decisions on
sites configured to use it. The pinned oracle comparison and Chrome
grant/revoke flow passed. Write authorization remains on existing policies.
See [COMPATIBILITY](COMPATIBILITY.md#stored-read-and-select-permissions).

Stored Read and Select permissions were committed as `33fbbe3`.
[Stored write permissions](PLAN.md#m4-stored-write-permissions) now
govern Create, Write and Delete on configured sites. Desk can grant
owner-only Write or Delete, and revocation applies to the next save.
See [COMPATIBILITY](COMPATIBILITY.md#stored-write-permissions) for
oracle, PostgreSQL, Redis and Chrome evidence.

Stored write permissions were committed as `86322ce`.
[Field permission levels](PLAN.md#m4-field-permission-levels) now work
for parent records and child rows. Desk can author a field's level and
grant Read or Write for that level. See
[COMPATIBILITY](COMPATIBILITY.md#field-permission-levels) for oracle,
PostgreSQL and browser evidence and the new-child input difference.

Field permission levels were committed as `0ad9028`.
[User Permissions](PLAN.md#m4-user-permissions-for-linked-records)
now cover static Links on parent records. Desk can add or remove
company restrictions, including one that applies to a named DocType.
See [COMPATIBILITY](COMPATIBILITY.md#user-permissions-for-linked-records)
for the oracle, PostgreSQL and browser evidence.


User Permissions were committed as `67f0342`. The permission model
correction installs Core metadata on a fresh site and stores permission
rules as documents and child rows. The development bootstrap contains
no upgrade path for the earlier prototype tables. See
[COMPATIBILITY](COMPATIBILITY.md#permission-doctypes) for the model checks.

The Core permission DocType correction was committed as `146d622`.
[Document sharing](PLAN.md#m4-document-sharing) now supports a read-only
grant to one user through Core DocShare. Desk can grant and revoke it,
and the oracle, PostgreSQL and Socket.IO browser checks passed for the
covered cases. See [COMPATIBILITY](COMPATIBILITY.md#document-sharing).

Read-only sharing and the sidebar layout fix were committed as
`5af3a63`. The next sharing slice adds an individual Write grant.
The recipient can open and edit the shared draft at their permitted
field levels. Revoking Write leaves Read in place and blocks a save
from an already open editor. See [COMPATIBILITY](COMPATIBILITY.md#individual-write-shares)
for the pinned oracle, two-site PostgreSQL and Chrome checks.

The sharing review moved site selection to one authoritative boundary.
DocShare operations use the selected engine's database directly. Desk's
role permissions and share rows now come from form document info, and
the share list keeps Frappe's row response. The architecture review
and runtime replay are recorded separately in COMPATIBILITY.

The cross-domain audit corrected repeated site selection, Desk sort and
child bundle behavior, hash naming and ownership of realtime events.
The upstream-to-Emerald package and file mapping is in
[SOURCE_MAP](SOURCE_MAP.md#implemented-emerald-entry-points). See
[COMPATIBILITY](COMPATIBILITY.md#cross-domain-parity-audit) for the
verified contracts and open scope.

Individual Write sharing and the cross-domain corrections were committed
as `c6069e3`. The [Everyone shares plan](PLAN.md#everyone-shares) records
the native Frappe probe and approved acceptance cases. Desk now exposes
Everyone Read and Write on regular drafts. [Compatibility evidence](COMPATIBILITY.md#everyone-shares)
covers two-site PostgreSQL, realtime delivery and revocation in Chrome.

Everyone sharing and repository-wide function comments were committed
as `765363a`. The [delegated Share slice](PLAN.md#delegated-share) now
lets a recipient share the same draft with another user. The native
Frappe replay and browser flow verified that revocation blocks the next
sharing request and preserves individual grants already issued.

Delegated Share was committed as `bd01f36`. The
[permission cache plan](PLAN.md#permission-cache-infrastructure) records
the pinned cache behavior and the native concurrent revocation finding.
Emerald now caches role membership and User Permissions in Redis and
uses the approved PostgreSQL revision check to reject stale grants.

The permission cache was committed as `26689a7`. The next Gate 1
check replayed a committed role revocation with an open Socket.IO
connection on both runtimes. Emerald applied the approved
delivery-time check with the cache enabled. See
[realtime revocation evidence](COMPATIBILITY.md#realtime-delivery-after-role-revocation).

Gate 1 remains active. The
[site-managed User plan](PLAN.md#gate-1-site-managed-users-and-session-revocation)
records the source trace and two-site native results for User creation,
password login, and session revocation. The managed loopback site now
supports that flow, including the approved atomic disable and session
revocation. See [Emerald replay evidence](COMPATIBILITY.md#emerald-managed-user-and-session-revocation)
for PostgreSQL, Redis, race detector, and Chrome results.

The [default credential safeguards slice](COMPATIBILITY.md#default-password-policy-and-redis-login-lockout)
adds initial password validation and Redis login lockout. The pinned
oracle, two-site HTTP replay, and Chrome verified the covered cases.
System Settings administration and remaining session policies are open
in Gate 1.

Gate 1 now covers [managed browser idle expiry and refresh](COMPATIBILITY.md#browser-idle-expiry-and-session-cache-observations).
The two-site HTTP replay and PostgreSQL/Redis race checks passed.
PostgreSQL verifies Redis hits to preserve revocation after delayed
refills. System Settings administration and other authentication
policies remain open.
