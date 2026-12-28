# Compatibility evidence

Target: pinned Frappe Framework behavior in Go/Gin/PostgreSQL. ERPNext is
excluded. Statuses: missing, source-reviewed, implemented, differential-verified.
Runtime verification applies only to scenarios with recorded provenance.

| Capability | Status | Evidence / gate |
| --- | --- | --- |
| Frozen source pin | source-reviewed | lock, snapshot and check_reference.py |
| Upstream PostgreSQL implementation | source-reviewed | frappe/database/postgres/ and commands/site.py; experimental notice |
| Controlled framework-only oracle | implemented | Native M1-B acceptance below |
| Raw metadata | implemented | First M2 slice covers DocType JSON round trips |
| Effective metadata/customizations | missing | M4 |
| PostgreSQL schema synchronization | differential-verified (bounded) | Regular DocType creation and additive sync |
| Frappe patch/path conventions | source-reviewed | FRAPPE_CONVENTIONS.md; not implemented |
| Redis-backed Go jobs/scheduler | source-reviewed | Source contract only; no RQ wire compatibility required |
| Documents/transactions | differential-verified (bounded) | Named reads, child hydration and a read-only snapshot |
| Authentication/permissions | differential-verified (bounded) | Stored permissions, browser sessions, and the User lifecycle replay below |
| Resource/method APIs | differential-verified (bounded) | Named v1 reads and regular resource creation |
| Multi-site isolation | implemented (bounded) | Host routing with separate site databases in Gin |
| Desk form metadata | differential-verified (bounded) | Regular DocType bundle |
| Desk sessions | differential-verified (bounded) | Local cookie login, CSRF and logout |
| Desk browser workflow | browser-verified (bounded) | Custom DocType authoring, generated forms, create and reopen |
| Runtime scripting and SDK | missing | JavaScript/Goja selected; implementation and SDK/version/isolation pending |
| Jobs/realtime/workflows | missing | M6 |
| Files/reports/printing/email | missing | M6 |
| Install/migrate/backup/restore | missing | M6 |

The source archive pins framework source. M1-A records image-only linux/amd64
metadata in reference/runtime.lock.json. Native M1-B reads the installed
environment and pinned checkout while keeping sites, processes and data under
Emerald's reference cache. Keep source expectations separate from runtime
differential evidence, explain normalizations and retain meaningful differences.

## M1-A evidence and limits

Source integrity check passed for 5,777 files. Source observations: pyproject.toml requires Python >=3.14,<3.15; package.json requires Node >=24; Frappe CI references PostgreSQL 18.0; setup action installs redis-server without an exact server version; PostgreSQL support is experimental. The coordinator ran nine black-box tests, offline lock validation, whitespace/link checks and read-only Docker preflight successfully on an isolated candidate; Docker reported linux/amd64 and Compose 5.0.0. Final check and review evidence is supplied with the exact candidate fingerprint in the session. These verify preflight tooling, not framework runtime parity. No images were executed; M1-A does not run Frappe, Emerald or a differential scenario. Oracle/runtime parity remains unverified.

## Native M1-B evidence

Both sites passed the native checks before and after a full reset on Frappe
16.61.0 at `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5`, Python 3.14.10,
PostgreSQL 16.16 and Redis 7.0.15. The checks covered per-site PostgreSQL roles
and cross-site connection denial, HTTP ping and login, document and Redis cache
reads, public file routing, and HTTP 404 for an unknown host. A separate check
confirmed that the reset rotated the PostgreSQL superuser password and both
sites' database and administrator passwords.

Local provenance in `.cache/reference/provenance.json` records installed apps,
Python packages and fixture and settings hashes. These are native reference
observations. Emerald runtime parity still requires differential testing.

## M2 raw DocType evidence

The source-backed test round-trips the pinned Frappe
`frappe/desk/doctype/todo/todo.json`. Its `fields` array and `field_order` place
`allocated_to` differently. Emerald preserves both arrays independently.
The synthetic case also checks unknown top-level and nested field properties,
missing and null values, and numbers that exceed floating-point precision.
Formatting and JSON object-key order may change. This test covers the on-disk
definition. Effective metadata and runtime parity have their own acceptance
checks.

Run the source-backed test from the repository root after verifying the frozen
source:

```sh
EMERALD_M2_TODO_JSON="$PWD/reference/frappe/frappe/desk/doctype/todo/todo.json" go test ./...
```

## M3 named document reads

Frappe 16.61.0 at `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` defines the
loading contract in `frappe/model/document.py`. The named-record path selects
the full row and loads each stored child table by parent name, parent DocType
and parent field in ascending `idx` order. The client handlers in
`frappe/desk/form/load.py` and `frappe/api/v1.py` check record access and apply
field-level read restrictions after loading.

Emerald resolves base DocType and DocField rows in the site's database. It
loads named stored documents and applies the caller's read policy, then
filters the parent and child fields using the parent's granted permission
levels. The client boundary omits fields absent from metadata, apart from
standard document properties, and omits masked values conservatively.
Effective metadata customizations, Single and virtual documents, and general
role, share and mask-grant resolution remain outside this slice.

The saved Frappe ToDo resource observations returned 200 for the assignee,
404 with `DoesNotExistError` for an absent name, and 403 with
`PermissionError` for an unrelated user. The two test users had no explicit
roles or shares. The PostgreSQL 16 integration test uses the bounded ToDo
actor rules and maps those HTTP outcomes to reader results and error kinds.
It compares status, priority and the visible keys present in its fixture,
excluding timestamps, trace details and fields absent from the fixture.
The second DocType checks dynamic metadata, complete rows, child table
relationship predicates, field grants, SQL and JSON nulls, and exact numbers.

A live comparison on the isolated native reference site matched 29
`Has Role` children on `User/Administrator`, their parent relationship and
`idx` ordering. The field-filter probe checks that neither implementation
returns role rows without a level-one field grant. Frappe clears the field
and may serialize an empty array. Emerald omits the field in its client
document. This probe isolates the field filter from the record policy.

To repeat the Go integration test, set `EMERALD_M3_TEST_DSN` to a disposable
PostgreSQL database and run `go test -v ./internal/document`. Set
`EMERALD_M3_FRAPPE_OBSERVATIONS` to the saved native observation JSON to replay
the ToDo comparison.

## M3 named resource HTTP read

The pinned Frappe route and envelope come from `frappe/api/v1.py` and
`frappe/api/__init__.py`. The Go HTTP handler returns the filtered document in
`data` on success. It returns an `exc_type` with the error status for the
covered resource errors. The PostgreSQL integration test replayed the saved
native ToDo responses for 200, 404 `DoesNotExistError` and 403
`PermissionError` at the HTTP boundary. The comparison checks fixture fields
and status and exception type while excluding tracebacks and server messages.

Additional Go cases cover a restricted field, a mismatched site, a guest
actor, an encoded slash, a trailing slash and an unsupported method option.
The test uses injected request scope. Gin composition, production
authentication and site routing, method dispatch and link expansion have
separate scope.

## M3 Gin host routing

Gin v1.12.0 mounts the named resource handler. The site comes from the
configured HTTP host and authentication runs for that site. The integration
test uses two disposable PostgreSQL databases with the same ToDo name and
distinct descriptions. It verifies the returned site data, host normalization,
unknown-host 404, rejection of a credential for another site, and rejection
of site overrides through request headers.

The allowed, missing and denied ToDo responses match the saved pinned
Frappe observations for HTTP status, error type, and status and priority on
success. The native M1-B fixture independently exercised two hosts with
distinct records at the same name and a 404 for an unknown host. The Gin
test injects the authenticator and uses the configured HTTP host as its site
selector. Production session and token behavior is outside this comparison.

Run the two-site test with `go test -v ./internal/web`. Set
`EMERALD_M3_TEST_DSN` and `EMERALD_M3_SITE_B_DSN` to two disposable databases
and `EMERALD_M3_FRAPPE_OBSERVATIONS` to the saved ToDo observations to replay
the reference comparison.

## M3 regular DocType schema sync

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

## Desk form metadata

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

## Desk browser sessions

The loopback demo accepts Frappe-shaped login and logout requests and the
logged-user method. It creates expiring host-only `sid` cookies and
persists their hashed identifiers, actors, CSRF state and expiry in the
site's PostgreSQL session table. Cookie writes require a matching
`X-Frappe-CSRF-Token`. Emerald Desk reads the token from the authenticated
identity response when it starts or resumes a session.
Bearer access follows the existing route. The cookie is HttpOnly, and
the demo rejects cross-origin browser logins.

The native comparison used an isolated clone of the pinned Frappe site.
It matched supported login and logout response properties, HttpOnly and
Path attributes, authentication failure, authenticated identity, the
missing-CSRF error and rejection of a replayed cookie after logout.
The oracle obtains its token from the session API used by Desk boot.
User identities, random tokens, expiry times, and extra cookies and
error fields are outside the comparison. The compiled demo reused the same
cookie and CSRF token across two processes and a restart. It also verified
that logout in one process invalidates the cookie in another.

Pinned Frappe persists sessions in PostgreSQL and caches active sessions in
Redis. The original slice used fixed expiry in PostgreSQL. For the
managed site’s current behavior see [browser idle expiry](#browser-idle-expiry-and-session-cache-observations). Set `EMERALD_M3_DEMO_DSN` to a fresh database
and `EMERALD_M5_SESSION_OBSERVATIONS` to the saved JSON to replay the native
comparison with `go test -v ./cmd/emerald-demo`. The storage checks use
`EMERALD_M5_SESSION_DSN` and `EMERALD_M5_OTHER_SESSION_DSN` for two
disposable PostgreSQL databases.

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

## Current design work

Tenant-admin script authoring and mutually untrusted tenants are confirmed
requirements, not implemented isolation. Architecture/template choices remain
proposals. Reference integrity was checked for the pinned archive and 5,777
files. An independent source-derived template behavior contract is recorded in
ARCHITECTURE.md; it is not runtime evidence. The template evaluation ran no
engine, oracle or Emerald runtime cases. At preparation time, isolated checks
and final review had not run; see the fingerprint-bound session results for
current candidate status.
An earlier verifier quota failure is historical and does not replace the returned
contract.

## Resource lists

Pinned Frappe v16.61.0 and Emerald returned the same two one-row pages
for a regular DocType with interleaved owners. The owner-only account saw
Alpha then Charlie, with the restricted field removed. The unrestricted
account saw Alpha then Bravo, including the restricted field. The Emerald
test also checked denial for a user without list access.

The comparison covers scalar projections, an explicit name order, ownership,
field permission levels and pagination. Desk uses a creation-descending
default with name as a stable tiebreaker. Custom default sorts, shares,
linked user permissions, query hooks, and general filters remain open.
Replay the comparison with `EMERALD_LIST_ORACLE` set to the saved capture
and `EMERALD_M3_TEST_DSN` set to a disposable PostgreSQL database.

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

## M5 browser acceptance

Chrome completed the full workflow in one session. The user signed in,
defined a DocType with a required title, saw a missing-title error, then
created, listed, edited and reopened a record under the same ID. A save
from an older form was rejected after a second write. Another owner's
record was absent from the list and denied when opened directly. The Desk
build and server ran with the pinned checkout, installed bench and assets
hidden. The Go suite independently replayed the saved list, update and
delete oracle cases.

The list uses metadata for its title column and displays the record ID
alongside it when a title field is available. Frappe's list filters and
toolbar actions are outside this browser comparison.

## Realtime document updates

An isolated Frappe v16.61.0 probe invoked the document's update notifier on
two sites with the same fixture record name. The Redis `events` channel
received no notification before commit and none after rollback. Commit
published `doc_update` to `doc:Reference Probe/shared`, with the matching
site namespace and the `doctype`, `name`, and `modified` payload keys.
It also published a separate `list_update` event.

This verifies native publication timing and message shape. Socket.IO
interoperability and browser delivery are acceptance checks in the first
realtime slice.

### Node.js Socket.IO transport evaluation

A disposable Node.js v24.20.0 server and client, both pinned to Socket.IO
4.8.4, passed connections over WebSocket and HTTP polling. The test delivered
`doc_update` to subscribers in the same site namespace, kept an identically
named room in another namespace separate, and covered denied subscriptions,
unsubscribe, revocation and reconnect. Session and read decisions came from
fixture callbacks. Emerald's Go session integration, publish path and Desk
behavior remain integration checks.

### Emerald realtime integration

The Node.js sidecar and framework Go routes passed an integration run with
real PostgreSQL sessions on two localhost sites. WebSocket and polling
clients subscribed to identically named records in separate site
namespaces. Updates went only to the matching site. An unauthorized
record subscription, a cross-site namespace choice, and an unauthenticated
handshake were denied. A rejected save produced no event. Unsubscribe and
reconnect passed. Revoking record access or the session stopped delivery.

In Chrome, saving in one Desk tab refreshed a clean tab on the same record.
When the second tab contained unsaved input, it preserved that input and
showed a conflict message. The first integration run used one sidecar.

### Redis delivery across sidecars

Emerald published `doc_update` to Redis after the database commit using
the same event, namespace, room and message shape as the pinned Frappe
probe. A live integration run used two independent Socket.IO sidecars
and two site databases. An update reached both sidecars on the matching
site. The same record name on the other site received no event. A revoked
session and a rejected save also received no event.

In Chrome, a tab connected through a different sidecar refreshed after
a save. A dirty tab retained its input and showed a conflict. After
Redis was stopped, the API still committed a save and reopened the
updated record. Pub/Sub does not replay missed notifications.

The browser regression check captured a real `doc_update` WebSocket frame
on a background tab connected to the other sidecar. It covered both a
clean form reload and preservation of unsaved input. Desk subscribes on
connection and responds to pushed updates. It uses the pinned Frappe
client's credential and reconnect settings for this flow.

### Realtime list updates

Pinned Frappe emitted `list_update` after create, save and delete, and
emitted nothing after rollback. The Redis envelope used the site
namespace, the `doctype:<name>` room and the `doctype`, `name`, and `user`
message fields. Emerald matched the browser event for all three
operations with the fixture names and actor mapped across runtimes.

Emerald reuses its list policy when a socket joins the DocType room
and before delivery. For owner-only access, private routing data lets
the sidecar omit events about another owner's record, including when
a record was deleted. The owner value remains inside the Redis envelope.
The list refreshes its current page through the standard list API.

Chrome received a pushed event from a different sidecar and refreshed
the open list in place. The integration check also verified suppression
for other sites, unauthorized owners, revoked sessions and failed saves.

## Child table writes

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

### Child DocType authoring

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

## Static Link fields

Pinned Frappe `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` exposed the
configured title as a suggestion label and stored the target document
name. A native test used an owner-only user to search overlapping
supplier titles. Only the user's own record appeared. An optional Link
could be left empty or cleared. Creating or saving with a missing target
returned HTTP 417 `LinkValidationError`, and the previous Link survived
the failed save.

Emerald compared those outcomes using `EMERALD_LINK_ORACLE`, the
disposable demo database and a second site database. The PostgreSQL test
also verified that a target present only on the other site was absent
from lookup and failed save validation. Search uses literal substring
matching on the document name and its readable configured title, with
name-prefix matches first. It applies list access before paging. Save
validation checks target existence in the current site transaction.
Chrome verified authoring the Link, searching by title, selecting a
supplier, and reopening and following the saved Link.

This slice covers regular draft forms. Dynamic Link, child-row Link
fields, custom search queries, additional metadata search fields, and
reverse-link handling for rename and deletion have separate scope.

### Link fields in child rows

Pinned Frappe `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` accepted a
static Link on a custom child DocType. Its search method accepted the
child as `reference_doctype` and returned only the owner's matching
Item. The parent could save a valid Link and an optional empty Link, and
could clear and relink retained rows. A missing Item in the second row
returned HTTP 417 `LinkValidationError` on create and update. The
rejected update preserved the earlier row's quantity and the parent
title.

Emerald's PostgreSQL test matched the search result, error status and
type, and persisted state. The comparison normalizes generated names
and error-message text. The test also checked that a valid Item on
another site cannot satisfy the Link and that a rejected create leaves
neither a parent nor any rows. Chrome verified creating the child
field, choosing a record by title, reopening and following the saved
Link, and rejecting a bad second row without changing the first.

To replay, set `EMERALD_CHILD_LINK_ORACLE`, `EMERALD_CHILD_LINK_DSN`
and `EMERALD_CHILD_LINK_SITE_B_DSN` with separate disposable databases.

## Stored Read and Select permissions

The isolated Frappe v16.61.0 oracle compared users before any grant,
after Select-only and Read grants, and after revocation. Select-only
allowed the configured Link title in lookup and list projections while
denying the named record read and omitting an ordinary custom field
from the list. Read permitted opening the record and expanded the
projection. Removing both privileges denied all three routes.

Emerald replayed those outcomes against PostgreSQL with the IDs and
DocType names mapped across runtimes. The test also rejected a permission
edit by the reader and verified that a grant on another site with the
same DocType and user did not affect the local site. Chrome verified
administrator grant and revocation from Desk with a separate, active
reader session. The local role editor is an Emerald method. It creates
custom rules on first save and leaves the DocType source definition intact.
See [Permission DocTypes](#permission-doctypes) for the current storage.

This slice edits a user's role assignment and the role's unrestricted
level-zero Read and Select rules. The trusted site configuration selects
the administrator and supplies authenticated identities. The demo provides
two fixture users when a reader token is configured. Creating users,
editing owner and field-level rules, metadata-driven write authorization,
User Permissions and sharing are outside this slice.

Replay the differential test with `EMERALD_PERMISSION_ORACLE`,
`EMERALD_PERMISSION_DSN` and `EMERALD_PERMISSION_SITE_B_DSN`.

### Stored write permissions

Pinned Frappe v16.61.0 allowed Create without allowing a subsequent
record read. Owner-only Write and Delete denied mutations of another
user's record. A second role with unrestricted Write allowed that
record to be updated, and removing the grant restored the denial.

Emerald's PostgreSQL replay matched the tested mutation statuses and
persisted results and checked that grants do not cross sites. A denied
parent update left its child rows intact, and the Redis subscriber saw
events only for successful mutations. Chrome exercised granting the
rules, creating, editing and deleting an owned draft, rejecting an edit
to another user's draft, and revoking Write while an edit form was
already open.

One response difference remains. Frappe's create response included a
submitted field even with a Create-only grant. Emerald returns only the
new identity when the actor lacks record Read, preserving the existing
response filter and the approved authorization boundary. The admin editor
covers level-zero grants, and the existing document lifecycle still
limits which records can be deleted.

Replay with `EMERALD_WRITE_PERMISSION_ORACLE`, the two disposable
permissions DSNs and `EMERALD_PERMISSION_REDIS_URL`.

### Field permission levels

The pinned Frappe v16.61.0 oracle verified that ordinary users can update
level-zero values while unauthorized changes to existing protected
parent and child values are restored. Read-only grants made those
values visible without permitting changes. Write-only grants allowed
a change while keeping the values out of the response. Frappe also
requires a role's level-zero rule before adding its higher-level rule.

Emerald replayed those outcomes on disposable PostgreSQL. It also
verified that list projections and Link title lookup respect the field's
Read level and that a grant never crosses sites. In two Chrome sessions,
an administrator authored both DocTypes, assigned and revoked field
grants, and the reader's parent and child controls reflected the grants.

On create, Frappe reset an unauthorized protected parent value to its
default but retained the submitted protected child value in the tested
case. Emerald discards unauthorized protected input on both the parent
and newly inserted child rows. This difference keeps the approved field
restriction in effect. Desk uses an Emerald metadata property for
writable levels. A child row uses the parent's levels.

Replay with `EMERALD_FIELD_PERMISSION_ORACLE`,
`EMERALD_FIELD_PERMISSION_DSN` and `EMERALD_FIELD_PERMISSION_SITE_B_DSN`.

### User Permissions for linked records

Pinned Frappe v16.61.0 let a role-authorized buyer see Company A, Company
B and requests with an empty optional Company Link before any restriction.
A rule for Company A scoped to Purchase Request filtered those requests
and their Company suggestions. It kept Company B accessible from other
contexts and kept the empty optional Link visible. A global rule filtered
Company B in all tested contexts. Removing the last rule restored the
original results. Creating, moving or deleting a restricted request
returned HTTP 403, and the failed update preserved the saved record.

Emerald matched those outcomes with two disposable PostgreSQL sites.
The comparison includes a page filled from allowed results and independent
rules for matching company IDs on both sites. Chrome exercised assigning
Company A from Desk, then moving the same signed-in buyer to Company B
and verifying list, Link lookup and named read behavior.

The slice covers static parent Links with Frappe's default non-strict
handling of empty Links. Emerald stores the rules in `tabUser Permission`.
Realtime document delivery reuses the named read decision. A restricted
live list with no explicit read shares continues to suppress
document-bearing updates. See [Document sharing](#document-sharing)
for per-record delivery checks for shared lists.

Replay with `EMERALD_USER_PERMISSION_ORACLE`, `EMERALD_USER_PERMISSION_DSN`
and `EMERALD_USER_PERMISSION_SITE_B_DSN`.


### Permission DocTypes

The pinned Frappe oracle verified the Core definitions and saved records.
`User.roles` contains `Has Role` child records and `DocType.permissions`
contains `DocPerm` child records. `Custom DocPerm` and `User Permission`
have their own document names. `Custom DocPerm.parent` identifies the
DocType, and `User Permission.for_value` is a Dynamic Link controlled by
`allow`. Deletion of a record referenced by a User Permission returned
HTTP 417 `LinkExistsError`.

Emerald's fresh-site setup synchronizes its Core definitions through the
schema layer. The document reader hydrated both child relationships,
and Desk administration wrote individual permission documents. PostgreSQL
verified the metadata, row relationships, record identities, first custom
override, a second bootstrap and the linked-target deletion result.
The existing role and User Permission differential cases used the new
storage. Chrome verified adding and changing a restriction from Desk.

The built-in definitions cover the permission-related fields of these
models. In this slice, the demo supplies User identities and the
permission managers own mutations to these system records. General
User administration and Frappe's complete Core metadata and lifecycle
remain separate. Use a fresh development database for this schema.

Replay with `EMERALD_PERMISSION_MODEL_DSN` and
`EMERALD_PERMISSION_MODEL_ORACLE`.

### Document sharing

The pinned Frappe oracle created an individual read-only `DocShare`
through `frappe.share.add` and removed it with
`frappe.share.set_permission`. A recipient without a role grant could
read, list and find the shared record. Another record remained denied,
as did edits and attempts to grant or revoke the share. Protected fields
stayed out of the response. A share also made the exact record visible
when its Company fell outside the recipient's User Permission scope.

Emerald registers the Core DocShare definition during model sync.
Its permission engine combines the named share with the actor's normal
query scope before pagination. The PostgreSQL tests verify the native
outcomes, persisted share identity, revocation and two-site isolation.
Socket.IO rechecks the named record when delivering a share-constrained
list event. A delete that removes the shared document also removes its
shares. Chrome verified that a recipient's live list refreshed for a
shared record and that revocation denied the next read.

The read-only baseline covers a single user on regular draft documents.
Submit, delegated Share, Everyone, email notifications and timeline
comments are outside the covered workflow.

Replay with `EMERALD_DOCSHARE_ORACLE`, `EMERALD_DOCSHARE_DSN` and
`EMERALD_DOCSHARE_SITE_B_DSN`.

### Individual Write shares

Frappe v16.61.0 checks the grantor's permissions in `frappe.share` and
cascades Write to Read in the Core DocShare controller. The native
probe confirmed that a grantor with Share and without Write cannot
grant Write. The recipient could save a regular field on the shared
record. Frappe restored a submitted level-1 value to its stored value
and denied editing another record. Revoking Write retained Read.
Revoking Read removed both rights.

Emerald uses the existing Core DocShare record, the `frappe.share`
methods and the document update transaction. The permission engine
checks the named Write share and supplies the actor's role-based field
levels to the existing update policy. The two-site PostgreSQL replay
checked grant and revocation, field protection and site isolation.
Chrome verified granting through **Allow editing**, saving as the
recipient, and rejection of the next save after Write was revoked.

The site binding follows Frappe's `app.init_request` and `frappe.connect`.
Emerald pairs a site with its database and engine at the web boundary.
Share operations open transactions on that engine's database. The
document policy entry points that receive a caller-owned transaction
still validate the caller's site.

The form path follows `desk.form.load.get_docinfo` and
`public/js/frappe/model/perm.js`. Desk reads role decisions and
stored shares separately and applies the current user's share to its
Edit action. `frappe.share.get_users` returns the DocShare rows in
`message`. The replay checks those rows, the form's sharing-related
permissions and the unreadable-record outcomes on both routes.

The form info endpoint covers the sharing portion of the Frappe
response. Timeline, attachments and other form info have separate
scope. The replay excludes the dynamic `impersonate` column, which
Frappe installs through Permission Type. Core sync preserves the
DocShare field ordering, defaults and search-index metadata.

For the differential replay, add `EMERALD_WRITE_SHARE_ORACLE` to the
read-only share replay environment.

### Everyone shares

The native Frappe probe exercised `frappe.share.add`,
`frappe.share.set_permission` and the Core DocShare model. A regular
draft has one Everyone row with a null `user`. Two authenticated users
without role grants could read the record and find it in list and Link
results. Guest and the unshared record remained inaccessible. Everyone
Write allowed an ordinary field update while preserving the protected
field. Removing Write kept Read, and removing Everyone Read preserved
the other user's individual Write share.

Emerald uses the same site-bound DocShare transaction and permission
fallback for named reads and writes, lists, Link lookup and realtime
authorization. The two-site PostgreSQL replay verified grantor denial,
reuse of the stored Everyone row, visibility before pagination, field
filtering, independent individual access and revocation. Chrome exercised
the Everyone controls, a live Socket.IO list refresh, a recipient save,
and denial on the next save after Write was revoked.

Replay with `EMERALD_EVERYONE_SHARE_ORACLE`, the two disposable DocShare
DSNs, and `EMERALD_PERMISSION_REDIS_URL` for realtime authorization.

### Delegated Share

Frappe's `frappe.share` methods check the grantor's effective Share right
on the record. The permission engine can obtain that right from a named
DocShare, and the Core DocShare controller makes Share imply Read. Desk
gets role permissions and share rows separately through form document
info, then applies the row for the signed-in user. Emerald follows those
boundaries through the site-bound share transaction, the same DocShare
fields and the existing Desk form info endpoint.

The pinned native probe confirmed that a user with Read and Share could
grant Read and Share on the same draft. It denied a grant of Write when
the grantor lacked Write and denied sharing another draft. Revoking
Share preserved Read and the grants previously issued to other users.
Revoking Read removed the selected grant and its delegated rights.
The two-site PostgreSQL replay compared those outcomes and confirmed
that the grant on the first site left the second site unaffected.
Chrome verified granting Share from Desk, delegating to a second user,
revoking Share, and denial from the recipient's already-open panel.

This slice grants delegated Share to individual users. Replay with
`EMERALD_DELEGATED_SHARE_ORACLE` alongside the Everyone share fixtures.

### Native permission cache observations

Frappe initializes its cache through `setup_redis_cache_connection` in
`frappe/__init__.py` and `setup_cache` in `frappe/utils/redis_wrapper.py`. The wrapper prefixes
hash keys with the site's database name and checks the request-local
copy before Redis. `get_roles` and `get_user_permissions` load the
`roles` and `user_permissions` hashes. Effective role permissions
are memoized in `frappe.local.role_permissions`. The realtime subscriber
uses the separate `redis_queue` setting.

Two independent pinned Frappe processes observed the same warm Redis
entries. Two sites with the same fixture user had separate hash keys.
Saving a User Permission evicted that user's restriction entry. Saving
a User with changed role membership evicted both of that user's entries.
Under sequential access, the next process saw the updated permission
or role. A rolled-back User Permission edit left the committed access
decision in effect.

In the controlled concurrent case, the eviction took place before the
writer committed. A second process filled Redis using the old committed
rows, and a third process still saw the old Write grant after the commit.
Clearing only the fixture's two entries restored the database decision.
The [permission cache plan](PLAN.md#permission-cache-infrastructure)
records the approved difference. Emerald commits changed permission
inputs and their revisions together, and then evicts Redis fields.
The authorization query compares a cached revision with the same
PostgreSQL snapshot it uses to read the inputs on a miss. Effective
DocPerm, ownership, and named shares are evaluated from the site database.

The PostgreSQL and Redis replay passed on two fresh sites with the race
detector. It exercised cold and warm reads, targeted eviction, rollback,
an unavailable Redis client, and the controlled stale refill. The stale
Write grant was denied after commit with both stale hashes still present
at the start of the check. The other site kept its original decision.
The User Permission HTTP replay also passed with the cache enabled.
Core permission model, role, write, field-level and sharing replays passed.

The native capture is in `.cache/permission-cache-native-observations.json`.
The Emerald replay log is in `.cache/permission-cache-checks.log`.

### Realtime delivery after role revocation

Frappe's `realtime/handlers.js` asks `frappe.realtime.has_permission`
before joining a document or DocType room. The Redis subscriber in
`realtime/index.js` emits to that room using its existing membership.
Emerald's `realtime/server.cjs` also requests a current decision from
the selected site's Go backend at delivery, as approved in the
[first realtime slice](PLAN.md#first-realtime-slice).

The pinned native Socket.IO probe subscribed a reader to both rooms,
then removed the only role granting Read. The permission endpoint
returned HTTP 403 after commit. A subsequent save still sent
`doc_update` and `list_update` to the existing socket.

The Emerald replay used a fresh PostgreSQL site and separate Redis
connections for the permission cache and realtime. The reader and
administrator both received the two events before revocation. After
revocation, the reader's record request returned HTTP 403 and the
same connected socket received neither event. The administrator
received both events from the same save. This verifies the approved
delivery-time check with the cache enabled.

Local probe logs are in `.cache/reference/realtime-probe/native.log`
and `.cache/realtime-role-revocation-emerald.log`.

### Native User lifecycle and session revocation

The source trace follows `frappe/model/sync.py` for Core User and
Has Role definitions and `frappe/installer.py` for internal `__Auth`
installation. The normal save entry points are `frappe/api/v1.py` and
`frappe/desk/form/save.py`. They hand the write to `model/document.py`
and `core/doctype/user/user.py`. The User controller owns email
naming, role cleanup, password handoff, and disabling. System Manager
grants are DocPerm rows and the User controller protects standard
users. Login uses `auth.py`, User credential lookup, and
`utils/password.py`. The browser cookie resumes through `sessions.py`.

The isolated native replay created an enabled System User, normalized
the email to lowercase, removed a duplicate role, and returned no
initial password. PostgreSQL held a salted PBKDF2 hash in `__Auth`.
Two distinct sessions could read a protected record using the assigned
role. An ordinary user could not edit Administrator. A System Manager
could disable the fixture User and could not read Administrator.
Administrator could not be disabled even from the administrator session.

After disabling the User, both session rows on the affected site were
deleted. A replayed cookie returned HTTP 401 `SessionExpired` on the
identity method and HTTP 403 `PermissionError` on the protected
resource. A fresh login returned HTTP 401 `AuthenticationError`.
On the other site, the same identity retained its session and record
access. Re-enabling allowed a fresh login while the old cookie still
failed.

A second disable request set the mandatory first name to an empty value.
The save returned HTTP 417 `MandatoryError` and the stored User
remained enabled. The previously valid session was deleted. In the
source, `User.check_enable_disable` calls `LoginManager.logout`
during controller validation. `sessions.delete_session` commits the
deletion before the document save reaches mandatory-field validation.
The [Gate 1 plan](PLAN.md#gate-1-site-managed-users-and-session-revocation)
records the approved difference for this failed-save behavior.

The native capture is
`.cache/reference/user-lifecycle-probe/observations-extended.json`.

### Emerald managed User and session revocation

Ordinary User resource writes and Desk saves use the document
creator and updater. The Core User controller supplies email naming
and normalizes the roles. The site bootstrap installs `__Auth`, and
the auth boundary verifies credentials before issuing a session
while holding the same User row lock as disable. A successful disable
deletes sessions in the User write transaction. A failed mandatory
field check preserves the stored User and its open sessions.

The managed loopback demo uses a stored Administrator credential
and the regular User and role models. The earlier two-account fixture
mode remains available for existing smoke tests. The bounded User
slice covers initial credentials for Desk users. See the next section
for default password scoring and login tracking. Website-user sign-in,
password resets, and the remaining session policies are open.

Chrome created a User through the standard Desk form, signed in with
its assigned role, and disabled the User through the same form. Normal
record and login requests were denied after disable. An already-connected
Socket.IO reader received no subsequent document/list event, and an
authorized control socket received both events from the same save.

The two-site HTTP replay passed with PostgreSQL, Redis permission caching,
and the Go race detector. It verified manager and reserved-user rules,
the PBKDF2 storage shape, role replacement with a warm cache, failed-save
rollback, login racing with disable, re-enable, and isolation between sites.
The separate permission cache, role, field, User Permission, and sharing
regression replays passed.

Local replay logs are in `.cache/user-lifecycle-checks.log`,
`.cache/user-lifecycle-permission-regressions.log`, and
`.cache/user-lifecycle-browser.log`.

### Default password policy and Redis login lockout

Frappe's User controller checks the initial password before saving the
User. `frappe/utils/password_strength.py` wraps zxcvbn with identity
context and a 128-character scoring cap. System Settings defaults to a
minimum score of 2. The native HTTP probe rejected a weak password with
HTTP 417 `ValidationError`, left the User absent, and accepted a strong
password.

The login manager owns the failed-attempt decision. The pinned defaults
permit eleven authentication failures, then reject the next request
within 60 seconds of the first failure with HTTP 500 `SecurityException`.
The native probe checked the account and the source address independently.
The same account and address could log in on a second site. Correct
credentials worked again after the original window expired.
The native capture is `.cache/reference/login-policy-probe/observations.json`.

Emerald keeps password validation on the User controller and uses the
Go zxcvbn scorer v1.0.1. Seven synthetic acceptance cases matched the
native scorer, covering common, short, and identity-derived credentials
as well as phrases and Unicode. Desk uses a generic password-requirement
message. The native scoring corpus and localized or pattern-specific
feedback remain outside this comparison.

Emerald's login manager uses site-prefixed Redis hashes
`login_failed_count` and `login_failed_time` on its cache connection.
It evaluates and updates the address and account together in an atomic
Redis script. The managed loopback server uses the connection address.
This slice covers the default settings with a reachable Redis cache.
The Redis-free demo and cache-unavailability behavior follow Emerald's
existing fallback. System Settings administration remains open.

The Emerald HTTP replay passed on two fresh PostgreSQL databases sharing
one Redis server. Weak initial passwords left both the User and credential
tables free of fixture rows. The replay matched the native failure count,
HTTP exception, lockout expiry, and site isolation. Unrelated accounts
and addresses on the same site could still sign in. Chrome passed the
weak-password message and the managed User lifecycle. The Redis tracker
transition test passed with the Go race detector.

Local Emerald evidence is in `.cache/login-lockout/emerald-checks.log`
and `.cache/login-lockout/desk-checks.log`.

### Cross-domain parity audit

The audit traced the implemented metadata, schema, document, API, Desk,
session, permission and realtime layers to the pinned Frappe owners in
[SOURCE_MAP](SOURCE_MAP.md#implemented-emerald-entry-points). Site binding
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
[Stored write permissions](#stored-write-permissions) and
[Field permission levels](#field-permission-levels) still apply. The
remaining framework capabilities and partially covered contracts stay
open in [PLAN](PLAN.md#release-gates-in-dependency-order).

### Browser idle expiry and session cache observations

Pinned Frappe 16.61.0 installs `tabSessions` from
`frappe/database/postgres/framework_postgres.sql`. The System Settings
DocType defines `session_expiry` as 170:00. On this installed site
`sessions.get_expiry_period` normalizes that setting to 170:00:00.
Its 240-hour fallback applies only if the setting is empty.
`auth.LoginManager.make_session` constructs `sessions.Session`.
Start writes a hashed sid to PostgreSQL and the site's Redis
`session` hash. Resume checks Redis first and reads the database on
a miss. CookieManager.init_cookies renews the sid. On successful
dispatch `app.sync_database` schedules Session.update after response.
The threshold comparison is strict. Expiry and logout use
`sessions.delete_session`, which commits deletion before eviction.

The two-site native HTTP probe issued a new Administrator cookie
and observed Max-Age 612000 on login and resume. With only that
fixture's timestamps adjusted, warm reads at 590 seconds kept
lastupdate unchanged and reads at 605 seconds advanced it. Evicting
a ten-second-old entry caused a refresh and refill. Both warm and
cold expired reads returned HTTP 401 SessionExpired and removed the
row and field. The other site rejected the cookie. Local capture
`.cache/reference/session-probe/observations.json` records HTTP status,
message, exception, Max-Age, sid equality, row presence, timestamp
change and cache presence for each resume.

A separate controlled probe logged out, observed 401, then restored
the pre-logout cache field to simulate a delayed refill. Native
get_logged_user returned HTTP 200 Administrator with no session row.
Evicting the field restored 401. This tested the stale state directly.
It did not measure the frequency of a concurrent race. Local evidence
is in `.cache/reference/session-probe/stale.json`.

Deliberate difference under the user's delegated choice. Emerald must
verify live PostgreSQL state even on a Redis hit. This costs a database
lookup but preserves logout and atomic User disable across stale refills.

Emerald keeps its existing PostgreSQL session table and explicit
expires_at column. The cache stores user, CSRF token and last_updated.
Lookup compares these against the live row. Redis therefore controls
refill timing and does not eliminate the PostgreSQL read. A successful
request updates the row only if its version is still current and the
session is live. Rotation, pruning and User revocation collect deleted
digests in the transaction and evict after commit. The existing
PostgreSQL-only mode uses the elapsed threshold. A configured but
unavailable cache behaves as a miss, which can increase database writes.
The default applies to managed browser sessions. Configurable System
Settings, impersonation deadlines and User activity metadata are outside
this comparison.

Emerald replay passed on fresh PostgreSQL databases with shared Redis.
Two loopback servers matched the native login, warm, other-site,
590-second, 605-second, cold and expired identity cases. The HTTP
probe also checked stable CSRF, successful resource refresh, rejected
CSRF without refresh, pruning, rotation, logout, rollback and disable.
Restoring a logged-out field produced 401 and eviction in Emerald.
The race detector passed for the session package and
TestUserLifecycleOracle, including competing login and disable.
Local replay script and output are in `.cache/session-refresh/check.sh`
and `.cache/session-refresh/replay.log`.

### System Settings Single and authentication policies

**Source and native observations.** Frappe 16.61.0 at
`8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` defines System Settings in
`frappe/core/doctype/system_settings/system_settings.json` with
`issingle=1` and System Manager read, write, create and share rights.
`database/postgres/framework_postgres.sql` installs tabSingles with
doctype, field and text value plus an index on (doctype, field).
PostgreSQL updatedb skips Single tables. Installer.init_singles skips
populated Singles and saves new defaults without mandatory validation.

`model/document.py` load_from_db uses Database.get_singles_dict with
optional row locking, falls back to new_doc and fixes numeric types.
update_single replaces that DocType's rows. The v1 read and update
handlers check permissions separately and filter returned fields.
`desk/form/load.py` checks read access. The JS model uses the DocType
as the default name and form.js treats Singles as having no list.

SystemSettings.validate checks expiry and score. on_update clears
settings caches. get_system_settings uses request-local state backed by
client_cache.get_doc. User password checks and sessions.get_expiry_period
use that accessor. In contrast, auth.get_login_attempt_tracker calls
get_doc directly. Session cache expiry reads the stored session duration,
while the database fallback uses the current settings threshold.

The isolated HTTP probe used GET and PUT on
`/api/resource/System%20Settings/System%20Settings`. Administrator GET
and a GET with the final segment replaced by other both returned 200
with canonical name System Settings. Guest received 403 PermissionError.
Neither a regular System Settings table nor typed SQL columns existed.

| Field | Initial GET | Updated GET |
| --- | --- | --- |
| session_expiry | `"170:00"` | `"01:30"` |
| enable_password_policy | 1 | 1 |
| minimum_password_score | `"2"` | `"4"` |
| allow_consecutive_login_attempts | 10 | 1 |
| allow_login_after_fail | 60 | 3 |

All five were text in tabSingles. On the unconfigured fixture a valid
authentication-only PUT failed with 417 MandatoryError. Language and
time zone were unset. Supplying en and UTC allowed the save. Zero
expiry, missing enabled score and score 5 gave 417 ValidationError
with those prerequisites supplied. The save response retained cookie
Max-Age 612000. The next GET and a fresh login used 5400. Site B
retained the original settings and 612000.

Two failed logins from the same test address returned 401, then the
third returned 500 SecurityException. After the three-second window
another failure returned 401. Disabling password policy cleared the
score to an empty string. With threshold zero four failures returned
401. The probe restored site A's original System Settings rows and
verified the five original values. Local captures reside under
`.cache/reference/settings-probe/` in fresh.json and observations.json.
The Emerald comparison below covers storage and reads only.

**OpenCode coordinator source trace.** The pinned owners for the first
slice are:

- Definition and validation: `frappe/core/doctype/doctype/doctype.json`
  and `doctype.py`. `set_defaults_for_single_and_table` clears
  `allow_import`, `allow_rename`, `is_submittable` and `istable` for a
  Single; `check_unique_and_text` clears `unique` and `search_index`.
  `model/naming.py` (`set_new_name`) fixes a Single's name to its
  DocType.
- Install and sync: `model/sync.py` and `modules/import_file.py` import
  definitions. `DocType.on_update` calls `db.updatedb`, and
  `database/postgres/database.py` (`updatedb`) skips DDL when
  `issingle`. `installer.py` (`post_install`, `init_singles`)
  initializes only Singles with no `tabSingles` rows using `new_doc`
  with mandatory and validation checks ignored.
  `database/postgres/framework_postgres.sql` owns the shared
  `tabSingles` table and its `(doctype, field)` index.
- Loading and defaults: `database/database.py` (`get_singles_dict`,
  `get_values_from_single`) selects `(field, value)` rows by `doctype`
  with optional `FOR UPDATE`. `model/document.py` (`load_from_db`)
  uses that map, falls back to `new_doc` when no rows exist, and then
  applies `init_from_dict`, `init_valid_columns` and
  `_fix_numeric_types`. `model/create_new.py` (`get_new_doc`,
  `make_new_doc`, `get_static_default_value`) applies metadata defaults,
  including `__user`, `Today` and the first Select option, while
  skipping the title field's static default. `model/meta.py` and
  `model/__init__.py` distinguish value fields from layout and
  no-value fields. `model/document.py` (`update_single`) replaces the
  DocType's rows with the valid-field map, including `name` when it is
  present.
- Client read path: `permissions.py` (`has_permission`) resolves a
  Single under its canonical DocType name and disables strict User
  Permission checking for Singles. `api/v1.py` (`read_doc`) and
  `desk/form/load.py` (`getdoc`) check read access and field levels.

Emerald's owners remain `internal/schema` for definition storage and
`tabSingles` initialization, `internal/document/load_from_db.go` and
`load_locked.go` for the loader branches, and the existing permission
engine and field filter for exposed reads. No settings-specific
repository is needed.

**Single load comparison.** A second native probe used get_doc with
for_update and the requested name alias. The installed document had a
stored name of System Settings and a text idx of "0". Deleting all
settings rows inside the test transaction yielded default values and
the canonical name. Inserting only session_expiry produced the requested
name, missing Check as zero and missing Int and Select as null. A stored
Check of "2" loaded as 2. Rollback restored the original values.
A separate in-process metadata probe showed that stored JSON, Long Int
and Duration remained text and a Check containing "true" loaded as 0.
Local captures are `.cache/reference/settings-probe/single.json` and
`types.json`. These probes exercised the loader, without installing
additional DocTypes on the reference sites.

**Emerald implementation and checks.** OpenCode supplied the initial
Go implementation. Trusted schema sync accepts scalar Singles, skips
per-type DDL, rejects unsupported storage changes and initializes
tabSingles only when the type has no rows. The loader handles locked
reads, stored text and numeric conversion, and new-document fallback.
Exposed reads retain record and field filtering. List, create, update
and delete remain unavailable for Singles in this slice.

The local two-site replay synced the pinned System Settings JSON and
compared name, owner, docstatus, idx and the five authentication fields
against native installed, empty, partial and numeric Check observations.
The same DocType retained distinct values across sites. A competing
UPDATE timed out while the read transaction held row locks. Local runner
and captures are under `.cache/single-review/`. The schema fixture
separately covers repeat sync, two Singles, protected fields, denied
access, unsupported operations and ordinary document regressions. These
checks do not cover policy consumers or UI administration.

### Single saves and System Settings in Desk

**Architecture.** In the pinned v16 source, `desk/form/load.py` checks
read access and filters the loaded document. `desk/form/save.py` calls
`doc.save()` and filters the result. The resource update in `api/v1.py`
merges supplied values into the locked document. In `model/document.py`,
`_save` checks permission and freshness before `update_single` replaces
that DocType's rows. Emerald uses its existing form metadata, resource
API and `document.Reader.Update`. The locked loader takes the site's
DocType row lock before selecting the value rows for update. This keeps
competing writers serialized even when a save replaces every value row.

Managed setup installs the ten locale and authentication fields and the
Language Link target through schema sync. The Core controller owns expiry
and score validation, following `SystemSettings.validate`. Desk supplies
the zone choices and resets the score on re-enabling the policy, following
`system_settings.js`. This slice excludes unrelated settings and policy
consumers. No login, password or idle timeout behavior changes on save.

**Approved temporary setup difference.** Frappe's setup wizard sets the
required time zone and the form marks it read-only. Emerald has no setup
wizard yet. The user authorized a temporary choice in Desk while the value
is empty. After the first save it is read-only. Retire this exception when
[site setup](PLAN.md#gate-1-system-settings-and-authentication-policies)
owns the initial value.

**Native behavior.** The isolated two-site probe called `getdoc` and
`savedocs`. A System Manager could load and save. An actor without access
received 403 PermissionError on both operations. Missing required locale
values produced 417 MandatoryError in the fresh installation probe.
Expiry `00:00` produced 417 ValidationError without a persisted change.
Saving `02:15` succeeded and a stale save returned 417 TimestampMismatchError.
Administrator saw the change while the second site retained `170:00`.
Disabling password policy cleared the score. The probe restored the
original settings. Local captures are `desk.json` and `fresh.json` under
`.cache/reference/settings-probe/`.

**Emerald replay.** Fresh managed sites matched the native statuses, error
types and five authentication values above through the resource API.
Two concurrent updates with one timestamp produced one success and one
stale error. A rejected Language Link preserved the saved version. The
locked-read replay blocked a direct competing update. Chrome exercised
navigation, score toggling, saving and reopening, initial locale selection,
the subsequent read-only time zone and regular list and new-record routes.

The pinned Language catalog and all 438 zone names matched. Native
`desk/search.py` and Emerald's permission-filtered Link search both
returned English (en), then Svenska (sv), for `en`, with identical values,
labels and descriptions. The PostgreSQL test also denies suggestions
without target list access. Local evidence is in
`.cache/reference/settings-probe/link-display.json` and
`.cache/single-desk/{check,labels,race}.log`.

### Site login attempt limit

**Architecture.** The Core System Settings Int field defaults to 10.
In pinned `auth.py`, `LoginManager.authenticate` and
`get_login_attempt_tracker` use a direct Single read. Emerald's login
manager reads the same field through `document.GetDocInTransaction` on
the bound database when tracking is configured. The existing atomic Redis
script checks whether either prior count strictly exceeds a positive limit.
Frappe's `SystemSettings.set_defaults` reaches `defaults._clear_cache`
and `cache_manager.clear_cache`. For this setting Emerald clears the two
affected site hashes after a committed limit change. This check covers
limit changes with reachable Redis and a fixed 60-second window.

**Native and Emerald replay.** With a limit of 1, the first two failures
returned 401 AuthenticationError and the third returned 500 SecurityException.
On the second site the default allowed eleven failures before blocking.
Zero continued counting without blocking. The native counters disappeared
on a limit change. Emerald matched these sequences, including re-enabling
the limit. The two-site PostgreSQL and Redis replay also verified account
blocking across addresses, rollback preserving a lock and a limit change
leaving the other site's lock intact. Local captures are
`.cache/reference/settings-probe/{limit,counts}.json` and
`.cache/login-limit/replay.log`.
