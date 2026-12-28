# Delivery plan

## Approval state

The modular Go foundation, explicit site/actor/transaction context, coding standard and M1-A image preflight are approved. The user accepted D0 for native reference setup and approved M1-B on the existing bare-metal runtime. The user approved the standalone M1-C test tool and the first raw DocType slice of M2. Detailed feature engines and dependencies need separate decisions.

## D0: Design baseline

Review architecture, coding standard, dependency/version proposals, Goja/SDK/
isolation design, complete feature inventory, compatibility strategy and
milestone acceptance criteria. Keep approved stack choices in SPEC.md.
Resolve or explicitly defer each remaining choice. D0 is complete only after
explicit user approval; it does not approve M1.

Review template options and the corpus/checks/decision gates in
[ARCHITECTURE.md](ARCHITECTURE.md#evaluation-plan--draft-no-engine-selected).
D0 may explicitly defer template-engine selection. After D0, establish the
isolated oracle under the separately approved M1 plan; when it is available,
prepare a bounded template-evaluation plan for explicit approval. Return the
results and candidate choice for a separate user decision. No pre-D0 oracle or
engine installation/evaluation is authorized.

## Draft milestone map

Each milestone needs a bounded concrete plan and user approval before coding.
Split into atomic tasks using docs/templates/ATOMIC_TASK.md.

1. **M1 — Isolated reference runtime and comparison harness.** Framework-only
   pinned Frappe test site/app; isolated DB, Redis, credentials, ports and files;
   runtime/image/settings/data pins; deterministic seed/reset and provenance.
   Validate PostgreSQL support as experimental; report failure without
   normalizing it away.
2. **M2 — Raw metadata.** Preserve unknown properties, source field order and
   field_order separately; distinguish raw from effective metadata.
3. **M3 — First document engine.** Site context, Gin adapters, PostgreSQL schema,
   validation, naming, lifecycle, transactions, minimal auth/roles and resource
   CRUD. Acceptance should include differential errors/state, denied access,
   rollback and two-site isolation.
4. **M4 — Broader semantics.** Child tables, links, customizations, naming series,
   decimals, submit/cancel/amend, concurrency, sharing and permission-aware queries.
5. **M5 — Emerald Desk.** Build Emerald's browser UI over its own session,
   metadata and document APIs. Cover login, list/form, edit/save, permission
   failures and end-to-end DocType authoring. Use pinned Frappe for workflow
   and API comparisons. Plan realtime integration as a separate slice.
6. **M6 — Remaining framework and operations.** Separately planned slices for
   extensions/scripts, patches/install, jobs/scheduler, realtime, workflows,
   files, reports, printing, email, backup/restore, upgrades, search and templates.

These are draft boundaries, not approved acceptance plans or technology choices.
The entire pinned framework remains in scope. ERPNext remains excluded.

## Emerald roadmap to Frappe framework parity

### Target and approved boundaries

Use Frappe Framework v16.61.0 at
`8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` as the fixed target.
Match behavior at the boundaries users and apps depend on: DocType and app
files, API requests and errors, persisted state, Desk workflows, extension
hooks, background work, and site operations. Emerald ships its own Go/Gin,
PostgreSQL and JavaScript/Goja implementation and its own Desk. ERPNext and
execution of Python applications are outside the approved scope. Record and
obtain approval for any other intentional differences.

This roadmap expands the existing M1–M6 milestones into release gates. It uses
the existing approved stack and leaves pending engine choices to their slices.

### Starting point

The isolated oracle and reference fingerprint checks exist. Raw DocType
round-tripping, scoped document loading, basic schema sync, draft CRUD,
session-backed Desk forms, custom DocType authoring, child table authoring and
static parent Links are implemented with bounded evidence. Child-row Links
have passed their bounded checks and await commit approval. Live record and
list updates have been exercised across Redis and Socket.IO sidecars. Runtime
roles, effective custom metadata and the full document lifecycle are open.

The initial source inventory found 332 DocType definitions and 409
upstream test modules at the pin. These are discovery inputs, not a
count of all public behavior or a claim of coverage. Existing coverage maps
from COMPATIBILITY.md and recorded captures. Add the public API and CLI
surfaces, browser workflows, events, app hooks and side effects as named
contracts. Each contract maps to a source entry point, release gate, scenario
and evidence. Give uncovered cases an explicit status.

### Release gates in dependency order

| Gate | Scope and order | What must work end to end |
| --- | --- | --- |
| 0. Baseline and coverage | Reuse M1–M3 oracle, raw metadata and document evidence. Map upstream tests to capabilities, including authentication, public v1 and v2 APIs, and site boundaries. Add reusable fixtures and keep a compatibility ledger. | Replay the existing scenarios from a clean fixture. A deliberate difference fails the comparison and reports its scenario and contract. |
| 1. Identity and authorization | Complete site-scoped users, roles and sessions. Build effective role rules and the Desk permission admin flow. Cover read/select and queries first, then writes, ownership, field levels, User Permissions, shares, and permission revocation on realtime delivery. | An administrator grants and revokes access in Desk. The same persisted rules govern document and list APIs, Link results, field visibility, writes and socket delivery. Compare denied and cross-site cases. |
| 2. Metadata, ORM and lifecycle | Implement effective custom fields and property overrides, metadata cache invalidation, field semantics, naming rules and series, exact numerics and precision, validation hook ordering, child relations, Dynamic Link and reverse-link behavior. Add submission, cancellation, amendment, concurrency checks, version history and the corresponding API operations. | Customize a DocType, create and edit a linked document, submit, cancel and amend it, and inspect the saved child rows, version history and errors. Verify rollback, migration of existing records and same-name sites. |
| 3. Desk and developer workflows | Complete the metadata-driven form/list behavior, filters, search, workspace, bulk actions, import/export, customizations and attachment workflows. Complete public query/API surfaces and standard DocType authoring within the approved app layout. Reuse existing realtime transport. | An administrator defines and customizes an app DocType, imports records, filters them, edits one and exports the authorized result. Run the same workflow in the pinned oracle and compare outcomes. |
| 4. App lifecycle, extensions and background work | Implement site and app install/remove, fixtures, hook dispatch, model sync and pre/post sync patches, then upgrades. Define the JavaScript SDK and prove tenant isolation before enabling tenant-authored scripts. Add Redis cache, queues, workers, scheduler and workflow execution. Evaluate engines against pinned cases before adoption. | Install a sample app with patches and fixtures, upgrade it twice, run scheduled and queued work, and verify retries, site isolation, and failed-patch behavior. Verify a site cannot reach another site's data or capabilities through a script or job. |
| 5. Remaining framework modules | Break out files, attachments and access, reporting, templates/printing/PDF, email, notifications, search, website/portal/web forms, translation/localization, communications, contacts, automation, integrations, Flow, Studio and remaining pinned modules as individual subplans. Select template and other engines using the approved comparison process. | Each module ships with its own browser/API or job flow and comparison cases. Track coverage against the source inventory and expand discovery to capabilities with no DocType definition. |
| 6. Operations and parity release | Finish site provisioning/configuration, deployment, backups, restore, upgrades, observability and operational CLI. Triage remaining unverified cases and approve documented differences before claiming full parity. | Build and start Emerald without Frappe in the environment, provision two sites, install a test app, run the cross-layer workflow suite, then upgrade and restore it with data intact. |

### How to decide that a slice is done

1. Establish the pinned source contract and run a matching fixture on the
   isolated oracle before writing or changing runtime behavior. Capture
   identities, role settings, requests and results with provenance.
2. Compare both runtimes at their public boundaries. Assert status/error
   type, response data and ordering, persisted state, emitted events, and
   failure behavior where applicable. Normalize only explicitly documented
   values such as generated IDs or times. For Desk compare the actions and
   outcomes using the two products' own interfaces.
3. Keep a coverage ledger with missing, source-reviewed, implemented, and
   differential-verified states. Record the exact evidence and scope. A source
   reading, a passing demo or a passing test on only one runtime cannot
   establish parity. Treat failures and unavailable required evidence as open.
4. Run the relevant Emerald checks including disposable PostgreSQL, Chrome,
   isolation, concurrency and upgrade checks. Keep the source freeze and
   prove Emerald can build and run independently of Frappe.
5. Publish milestone evidence and remaining gaps before advancing to the
   next approved slice. A release can claim framework parity only after every
   in-scope capability has a defined acceptance result or an approved,
   published difference.

### Immediate sequence

After child-row Link support, the first proposed slice is the metadata-driven authorization editor
and runtime read/list/lookup enforcement, with the acceptance cases in Gate 1. In that milestone, map the existing API, Desk and
realtime evidence into the coverage ledger while adding the new scenarios.
Before entering the remaining-module gate, turn every unmapped pinned module
into named contracts with an acceptance owner and a release gate.

## M1 planning outline

M1-A, native M1-B and the standalone M1-C tool are approved within the bounds below.

- M1-A (approved, image preflight only): pin immutable linux/amd64 image references and validate lock/source binding. The preflight checks Docker CLI, Compose version and daemon platform; it does not pull/build/start images, test network access, install toolchains or claim oracle readiness.
- M1-B (approved, native): use the existing installed Python environment and
  pinned Frappe source read-only. Create two framework-only sites with a dedicated
  fixture app and fresh credentials. Manage project-owned PostgreSQL, Redis,
  files and loopback ports. Check authenticated document and cache reads,
  public file routing, database role separation and unknown hosts before and
  after a full reset. Record the observed runtime and fixture provenance.
- M1-C (approved): add a standard-library HTTP capture and comparison tool in
  `tools/refcheck/` with its own Go module. Use the pinned Go image for checks.
  Record request, source and runtime provenance. Capture Frappe ping twice,
  compare status, content type and body, and demonstrate detection of an
  intentional status mismatch.

M1 acceptance must distinguish reference capture/comparator checks from genuine
Emerald-versus-Frappe runtime parity, which requires implemented Emerald behavior.
The isolated M1 oracle may support a later template evaluation, but does not
automatically authorize it; seek approval of that bounded evaluation plan first.
Two sites establish correctness cases, not production capacity. The concrete
module path, exact image/dependency pins and task boundaries need M1 review.
Each completed atomic task still needs independent verification/review and its
own user commit approval. No service or package has been installed for this draft.

## First M2 slice

Add a raw DocType reader and writer to the Emerald Go module. Preserve both the
order of `fields` in the source file and the separate `field_order` value.
Round-trip all JSON properties, including unfamiliar values and exact numbers.
Check the pinned Frappe ToDo definition and a synthetic definition that covers
unknown properties and missing versus explicit null values. Effective metadata
and document storage have separate scope.

## First M3 slice

Load a named document through a site-bound reader. Resolve stored DocType and
DocField metadata at read time, load the whole record, and hydrate its stored
child tables in order. Use a separate read policy and metadata-based field
filter for client reads. Verify ToDo against the pinned Frappe outcomes and use a
second DocType to exercise child hydration and field permissions on disposable
PostgreSQL with pgx v5.11.0. HTTP routing, effective metadata customizations,
general role and share resolution, and writes have separate scope.

## M3 resource read slice

Expose a named document at `GET /api/resource/{doctype}/{name}` through an HTTP
adapter. The web layer supplies the trusted site, authenticated actor and
site-bound reader. Return the filtered document in `data` and compare the
allowed, missing and denied ToDo responses with the pinned Frappe API.
The adapter uses the Go standard library. Wiring it into the Gin server
depends on the Gin version and the site's routing and authentication setup.

## M3 Gin site routing slice

Pin Gin v1.12.0 and mount the named resource handler in a Gin router. Resolve
each HTTP host against the configured sites before invoking the site's
authenticator and reader. Test the same ToDo name on two separate PostgreSQL
databases, an unknown host, a site-scoped credential and the saved Frappe ToDo
outcomes. Production configuration loading and session and token
authentication are separate work.

## M3 DocType schema sync slice

Synchronize one regular DocType definition from its Frappe JSON path. Preserve
the source definition, register base metadata, and create the table in a
site-bound transaction. A repeat import preserves rows, and adding a supported
field adds its column. Verify against the pinned PostgreSQL oracle and read a
fixture record through Gin from the generated table. The runnable create/read
demo, full migration lifecycle, and additional schema operations have their own
acceptance checks.

## M3 local DocType demo slice

Start the local command against an empty PostgreSQL database and import
`Demo Task` from its Frappe-style path. Create the record with the demo
HTTP endpoint and read it back with the existing Gin resource handler.
Compare the covered create, read and missing-title responses with the pinned
Frappe API. Session authentication, general document writes and Desk form
generation have separate scope.

## M3 metadata-driven resource creation

Use the site's synchronized DocType metadata to create regular records through
`POST /api/resource/{doctype}`. Check the site's create policy and input field
levels, apply supported defaults, validate required fields, assign ownership
and generate a hash name. Insert in one transaction and apply read permissions
to the response. Verify a second DocType using its JSON definition and the same
Go route. Controller hooks, child writes, and other naming rules have separate
scope.

## Desk form metadata slice

Implement the pinned Desk metadata method in Emerald for synchronized regular
DocTypes. Use the configured site's catalog and a metadata access policy. Compare
the `docs` envelope, field order and metadata, user settings shape and
error statuses with pinned Frappe. Browser startup, sessions and DocType
authoring have their own acceptance checks.

## Desk browser session slice

Exercise the existing loopback demo with a browser session. Accept the pinned
login request shape, persist the site-scoped session in PostgreSQL, protect
cookie writes with the pinned CSRF header, and revoke the session on logout.
Compare supported responses with the native Frappe oracle. Verify that
separate web processes share the session state across restart and logout.
Emerald Desk uses this session boundary in a later slice.

## M5 browser slices

1. **Open and use generated forms.** Sign in through Emerald Desk, open
   Demo Task and Demo Note, and create and reopen records. One form renderer uses
   each DocType's effective metadata for field types, order, required fields and
   defaults. The server validates writes and enforces record and field
   permissions. Demonstrate rejected invalid input and denied access.
2. **Define a DocType in the browser.** As an authorized actor, create a regular
   DocType with fields and save it. Verify that the site persists its definition,
   creates its PostgreSQL table and makes its form available from the same
   metadata and document paths. Create and reopen a record from that form
   without a manually imported definition or a server restart. Verify that an
   unauthorized actor cannot create the DocType and that a failed save leaves
   neither published metadata nor a partial schema.

For each browser slice, build and run Emerald with the Frappe checkout,
installation, service and assets unavailable. Compare the in-scope actions,
validation, permission outcomes and persisted state separately against the
isolated oracle. Compatibility evidence covers workflow behavior and API
contracts.

The first browser slice uses embedded HTML, CSS and JavaScript in the loopback
demo. It uses the available session, form metadata, create and named-read APIs.
Verify typed controls and the static Select default, rejected input, exact
currency and JSON values, record ownership checks, and session handling in a
browser. Listing records and editing existing records require additional
document APIs.

The authoring slice adds a DocType editor and a sidebar driven by the site's
permission-filtered form catalog. It covers custom, regular, hash-named
DocTypes using fields already supported by the renderer and document engine.
The existing DocType import path and interactive authoring share schema sync.
Verify denial, duplicate definitions and rollback after a failed catalog write.
Editing existing definitions, child tables, and configuring role permissions
have separate scope.

## First realtime slice

The first integration connects Emerald's framework HTTP server to one
Node.js sidecar on the same host. The approved transport uses the official
Socket.IO server and client at 4.8.4. Desk reaches the sidecar through
Emerald's site router. The sidecar manages connections and rooms. The Go
backend authenticates the session, checks document access and publishes
updates after commit.

- Authenticate the socket through the site's existing session boundary.
  Resolve the site from the trusted host and bind the socket namespace
  to that site. Check record read access before joining a document room.
- Send `doc_update` with the DocType, record name and modification timestamp
  after a successful update commits. Keep events scoped to the site and
  document, and check that access is still valid when delivering an event.
- In Desk, refresh a clean form when a newer version arrives. Keep unsaved
  input in a dirty form and show a conflict message. Keep the existing stale
  save check on the HTTP update path.
- Verify two tabs on the same record, identical record names on two sites,
  an unauthorized subscriber, revoked access, and a failed or rolled-back
  save. Check subscription, unsubscribe and reconnect with the chosen client.

List notifications, presence and background job events are separate slices. The isolated Frappe publication results are in
[COMPATIBILITY](COMPATIBILITY.md#realtime-document-updates).

## Redis delivery for document updates

Replace the Go-to-sidecar HTTP publish call with Redis Pub/Sub, following
the pinned Frappe event flow. Go publishes the event, site namespace and
document room after PostgreSQL commits. Each Node.js sidecar subscribes to
the deployment's realtime channel and forwards eligible events to its own
Socket.IO clients. Keep the existing Go session and document permission
checks at subscription and delivery.

Acceptance uses two sidecars, two sites with identical document names,
and a real Desk save. A tab connected to the other sidecar on the same
site receives the update. A different site, a revoked session and a rolled
back save receive no event. A Redis interruption must leave the database
save successful. Reconnecting or reopening the form reads the current
document. Redis Pub/Sub does not replay events missed during an outage.

The disposable transport probe passed with go-redis 9.22.0 on Go 1.25.1,
node-redis 6.4.0 on Node.js 24.20.0, and Redis 7.0.15. The Go publisher
delivered the site-scoped event to two independent Node.js subscribers.
The earlier go-redis 9.24.1 candidate requires Go 1.26.
The pinned clients are approved for the Redis realtime integration.

## M4 static Link fields

Approved slice. In Desk, an author can add a `Link` field targeting
a regular DocType, and a record editor can search for and select a target
document. The field stores the target's document name. Start with a Link
on a regular draft form, such as a Purchase Request linked to a Supplier.

- Resolve the target DocType from field metadata. Use the existing site
  and list permission boundary for bounded lookup results. Determine
  search matching, permission behavior and error responses against the
  pinned Frappe oracle before implementation.
- Validate the target on create and update in the document transaction.
  Compare a valid link, an optional empty link, and a missing target.
  Check that lookup excludes denied records and that a record on another
  site cannot satisfy validation.
- Verify in Chrome that a user can author the field, find and select a
  target, save the source record, and reopen the saved link.

Dynamic Link, Link fields in child rows, and reverse-link checks on
rename and deletion are separate slices.

## M4 Link fields in child rows

Approved slice. A child DocType can define a static `Link` to a regular
DocType, such as Item on a Purchase Order Line. The row editor uses the
same Link suggestions as a regular form. Lookup takes the child DocType
as its field context and applies the target's list access.

Compare authoring, owner-filtered lookup, valid and optional empty
values, failed create and update, and changing a retained row against
the pinned Frappe oracle. Verify that a cross-site target and a missing
target both fail validation without saving any part of the parent or its
rows. Exercise authoring, selection, save, rollback and reopen in Desk.

## M4 stored Read and Select permissions

Approved first authorization slice. Use an engine bound to the site database
to resolve role membership and the effective DocType permission rows inside
the operation's transaction. Support a trusted site administrator administering
role memberships and level-zero Read and Select rules in Desk. Keep the base
definition intact when custom rules are first saved.

Acceptance compares no access, Select-only access, Read access and revocation
with pinned Frappe across record reads, list projections and Link lookup.
Verify unauthorized administration, independent sites and a still-signed-in
reader seeing changes on the next request. General user management,
write rules, field-level rule editing, User Permissions, shares and broader
realtime authorization have separate slices.

## M4 stored write permissions

Approved authorization slice. Use the same site-bound permission
engine for Create, Write and Delete on regular draft documents. Let the
site administrator manage these level-zero rules alongside Read and Select.
Use the existing write transaction for the decision. For update and
delete, evaluate the effective rule against the locked saved record.

Start with unrestricted Create and with owner-only Write and Delete.
Compare how Frappe applies owner rules when multiple roles grant the same
action, whether Create implies Read, and how role changes affect the next
save for an already signed-in user. Verify denial leaves document data,
child rows and realtime events unchanged. Keep record visibility and
write authorization independent so a write grant never exposes document
fields the actor cannot read.

Acceptance in Desk uses two users and the same draft DocType. An
administrator grants one user Create and owner-only Write and Delete.
That user can act on a draft they own and cannot edit or delete another
user's draft. Revoking Write blocks the next save without signing the
user out. Compare the same scenarios with pinned Frappe and exercise
two sites with matching user and DocType names.

Editing additional field permission levels, User Permissions and document
sharing remain separate follow-up slices.

## M4 field permission levels

Approved authorization slice. Support field permission levels on
regular draft DocTypes and their child tables. Let a DocType author set
a field's permission level when defining a new DocType. Let a site
administrator grant Read or Write for that level in Role Permissions.
Existing level-zero rules continue to govern access to the record.

Resolve level grants from the same effective role rules used for record
access. Apply them to named reads, list projections, Link suggestions,
and create and update inputs. A child row uses the parent's grants.
Compare how pinned Frappe handles a supplied field outside the actor's
level on create and on update, including whether it is ignored or
rejected and what value remains after saving. Also compare whether a
Read-only field stays visible and whether a Write-only field is returned.

Acceptance uses a draft DocType with an ordinary field and a level-one
field on both the parent and a child row. Two users share the same
record access. The user with the higher-level grant can see and edit
the restricted fields. The other user can edit ordinary fields but
cannot read or change the restricted values through Desk or the API.
Revoking the higher-level grant takes effect on the next request.
Repeat the check with matching users and DocTypes on a second site.

This slice adds level grants and Desk controls. Existing DocType schema
editing, User Permissions, document sharing and shared permission
caching have separate scope.

## M4 User Permissions for linked records

Approved authorization slice. A site administrator can limit an
authenticated user to specific records of a regular DocType. Start
with a Purchase Request that has a static Link to Company. A User
Permission for Company A restricts where the user's existing role
grants apply. Use the framework's User Permission terminology in
Desk and preserve the site and transaction boundaries.

Compare pinned Frappe's behavior for a permitted company, a second
company, an empty optional Link, and adding or removing the final
restriction. Cover `Applicable For` on a named regular DocType.
Apply named-record checks to reads and mutations. Apply list and
Link constraints before pagination. Verify that a user cannot move
a record into a company outside their allowed values and that a
denied save leaves the persisted state unchanged.

In the Desk acceptance case, an administrator limits a buyer to
Company A. In the buyer's existing session, verify that Company B
is absent from Link suggestions and purchase lists, and that
opening or writing a Company B request through the API is denied.
Change the restriction to Company B and verify the next request.
Repeat with identical user and company names on a different site.

Start with static Links on parent records. Tree descendants,
Dynamic Links, child-row restrictions, default selection and
document sharing have separate scope.


## M4 permission DocTypes

Approved correction. Install the Core permission definitions through site
model sync. Store Has Role under User and DocPerm under DocType. Store
Custom DocPerm and User Permission as named records. Use a fresh
development database. Verify the metadata, parent relationships and state
after repeat bootstrap against the pinned Frappe oracle. Replay the
existing permissions scenarios and exercise administration through Desk.

## M4 document sharing

Approved authorization slice. Implement a read-only share of one
regular draft document with one authenticated user. Follow the pinned
DocShare definition, its Core install path, the share grant and removal
lifecycle, and its interaction with record and query permissions. Install
the built-in DocType on a fresh development site.

First capture Frappe's decisions for who may create or remove a share,
what a recipient can read and list, whether the shared record appears in
Link lookup, and how the share interacts with User Permissions and field
levels. Use those results to define the behavior of the Go permission
engine and Desk. Apply list visibility before pagination and check
realtime delivery against the active permission decision.

In Desk, share one Purchase Request with another user. Verify the
recipient's access to the shared record, denial on another record, and
revocation in the existing session. Repeat with identically named users
and records on two sites. Test forbidden attempts to grant a share.
Sharing with everyone and permission caching are follow-up slices.

### Individual Write shares

Extend the individual DocShare workflow for regular drafts. Use the
existing share methods and document save path. Test Write implying Read,
denial when the grantor lacks Share or Write, field-level protection,
record and site isolation, and revocation on the recipient's next save.
In Desk, grant editing to one recipient, save from the recipient's open
record, then revoke editing while preserving Read.

### Everyone shares

Approved authorization slice. Extend the regular draft workflow with
Frappe's Everyone Read and Write permissions. Reuse the Core DocShare
record and the existing share methods. One Everyone share per record
has `everyone=1` and a null `user`. Individual shares keep their own
records. In Desk, manage Everyone access alongside individual access.

The pinned source paths are `frappe/share.py`, the Core DocShare
controller, and Desk's share dialog. The native probe confirmed that
two signed-in users without role grants could open, list and find the
shared draft, that Guest and unrelated drafts remained inaccessible,
and that Everyone Write let a recipient save an ordinary field while
preserving a protected field. Revoking Write retained Read. Revoking
Everyone Read removed the Everyone share and preserved an individual
Write share for the same record.

Replay those cases at the API and Desk boundaries. Verify that sharing
checks the grantor's Share and Read or Write permissions, includes
visible rows before pagination, and leaves the same named record on a
second site unaffected. Test realtime delivery for an active recipient
and its revocation in the same browser session.

### Delegated Share

Approved authorization slice. Add the Share right to an individual
DocShare on a regular draft. Use the existing Frappe share methods and
the stored Share field. A recipient who receives Share can manage grants
for that record. A new share always includes Read, and granting Write
requires effective Write on the record. Desk derives the Share action
from both role permissions and the current recipient's DocShare row.

Replay the native Frappe cases for a recipient who starts with Read,
gains Share, grants a second user Read and Share, and is denied when
trying to grant Write or share another draft. Verify that revoking
Share preserves the recipient's Read, prevents their next sharing
request, and preserves grants that other users already received.
Verify the same record and users on a second site remain isolated.
Granting the Share right to Everyone is outside this individual slice.

### Permission cache infrastructure

Approved authorization slice. Follow Frappe's cache ownership and
configuration. Initialize Redis cache independently of realtime. The
demo reads `EMERALD_CACHE_REDIS_URL` as its equivalent of Frappe's
`redis_cache` setting. Use site database namespaces,
request-local reuse and Redis hashes for `roles` and `user_permissions`.
Populate cache misses from PostgreSQL. Evaluate effective DocPerm rules
within the request and resolve ownership and shares for the named record.

The native oracle confirmed cross-process cache reuse, actor eviction
on User and User Permission changes, rollback behavior, and isolation
between sites. A controlled concurrent reader also repopulated both
hashes before the native writer committed. Its old Write decision then
survived the commit until the fixture's cache entries were cleared.

Approved deliberate behavior difference. Give each
actor's cached permission inputs a committed PostgreSQL revision. Change
the revision in the same transaction as a role membership or User
Permission update. Accept a cache entry only when its revision matches
the revision seen by the authorization query. Evict affected entries
after commit and fall back to PostgreSQL when Redis is unavailable.
Keep record share decisions on the database path so revocation applies
on the next operation.

Compare cold and warm reads, role updates, User Permission updates,
rollback and two-site isolation. Exercise a concurrent cache fill,
verify that it cannot preserve a revoked grant after commit, and check
the PostgreSQL fallback when Redis is unavailable.

### Gate 1 site-managed users and session revocation

Approved slice. On a fresh site, a
System Manager creates an enabled User in Desk, supplies an initial
password, and assigns an existing desk role. The User signs in with
their email and opens a document permitted by that role. The manager
then disables the User. Existing sessions lose access and new login
attempts are rejected. Re-enabling the User permits a fresh login.

Follow Frappe's ownership of the flow. Sync the Core User and Has Role
definitions through the existing DocType path. Use the regular document
save boundary with a User controller for identity normalization, role
validation, reserved-user rules, and enable/disable behavior. Apply
stored System Manager grants through the permission engine. Reuse
the existing role revision and eviction path when the User's roles
change. Keep DocType rules, shares, and record access in their existing
owners.

The site installer creates the internal credential store corresponding
to Frappe's `__Auth`. User lifecycle code hands the initial password to
the credential store for salted hashing. The projected User document
and diagnostic output must exclude the password. The auth boundary
binds the site first, resolves email credentials and enabled status,
then starts a session in the site store. Use the authority from that
same site when resuming sessions and authorizing realtime delivery.

Approved deliberate difference. Commit successful
disable and session revocation together in PostgreSQL. A failed disable
leaves both the User and existing sessions in effect. Serialize session
issuance against disable on the User row. Frappe's validation-time
logout commits session deletion before later mandatory-field validation,
which can revoke sessions on a save that ultimately fails.

Replay the native create, login, role-authorized read, manager permission,
reserved-user protection, disable, failed disable, and re-enable cases.
Check two existing cookies on the changed site, the same user on a
second site, an already-connected socket, and concurrent login and
disable. Check that the role revision changes with a saved membership
edit. Keep password reset, password-strength scoring and attempt
tracking, invitation mail, alternative login
identifiers, 2FA, Role Profiles, idle refresh, and Redis session-cache
parity explicitly open for their own slices.

### Gate 1 password policy and login lockout

Use the pinned Frappe defaults for the managed site. The User controller
validates initial passwords before saving the User or writing `__Auth`.
Frappe delegates scoring to zxcvbn, passes identity context, and enforces
the System Settings minimum score of 2. Verify rejected weak and accepted
strong passwords at User create, including that a rejection leaves no
User or credential row. Use the evaluated Go zxcvbn port
`github.com/trustelem/zxcvbn` v1.0.1. Compare its decisions to the
native fixtures before using it in the User controller.

The existing login manager owns attempt tracking. In a Redis-enabled
site, use the cache connection and Frappe's site-scoped
`login_failed_count` and `login_failed_time` hashes. Count the client
address for failed authentication and also the confirmed User for a
known account. Use the connection address on the loopback server.
After the eleventh failure within the default 60-second window, reject
the next request with the native HTTP status and exception type,
without issuing a cookie. Successful authentication clears the matching
counters, and a blocked request does not extend the window.

Replay account and IP locks independently, expiry, a successful reset,
and isolation between two sites using a shared Redis server. Keep
System Settings administration and Redis-free lockout outside this
bounded slice. Preserve the prior contract for the User row lock during
session issuance and disable.

### Gate 1 browser session idle expiry and refresh

Follow the installed System Settings default of 170 hours for managed
browser sessions. Issue and renew the HttpOnly sid cookie with a
612000-second Max-Age. Keep the same sid and CSRF token on resume.
Bind the session store and cache at site setup. Use the site-prefixed
Redis hash `session` with the same SHA-256 sid digest as PostgreSQL.
Keep Redis optional for Emerald's existing PostgreSQL-only setup.

Follow Session.resume and Session.update separately. Resolve identity
before dispatch. On a successful browser request, refresh an active
session after the handler when the elapsed time exceeds the smaller
of half its lifetime and 600 seconds, or after a cache miss. Exclude
logout, failed requests, bearer credentials and background realtime
authorization from idle renewal. Expired sessions must be rejected
and cleaned up. Preserve atomic User disable, login rotation, and
logout across workers. Test cold and warm resume, elapsed thresholds,
expiry, cookie renewal, site isolation and delayed cache writes.

For the user-delegated revocation decision, require a live PostgreSQL
session on cache hits. A delayed refill cannot authorize a deleted
session. Associate cached data with its durable version and identity.

### Gate 1 System Settings and authentication policies

The pinned [System Settings observations](COMPATIBILITY.md#system-settings-single-and-authentication-policies)
establish the need for scalar Single storage before policy consumers.
Gate 1 stays active through these steps.

1. **Single DocType storage and loading.** Extend trusted definition sync
   and installation for scalar Singles. Store the source and effective
   metadata including issingle, skip per-type DDL, and initialize absent
   settings from metadata defaults in the site's shared tabSingles.
   Reject unsupported combinations and changes between regular and Single
   storage. Do not overwrite saved values on repeat sync. Branch inside
   the existing document loader and locked loader. Load field/value rows
   by bound DocType, restore typed fields and canonical name, and fall
   back to new-document defaults when empty. Use the same permission
   engine and field filtering for exposed reads. Keep list, creation,
   deletion and updates unavailable until their contracts are supported.
   Test two fresh databases, a second Single, a missing row set, repeat
   sync, typed defaults, aliases, denied reads, field filtering, locked
   reads and regular document regressions. Use the native System Settings
   scalar observations as the comparison. No settings-specific repository.
2. **Single saves and System Settings administration.** Trace and replay
   Desk form loading and saving before exposing the UI. Use the ordinary
   form, controller hooks, permissions and transaction. Open a Single
   directly without a list. Follow update_single for atomic replacement
   and preserve fields outside the edited subset. Include the required
   locale fields and the password policy toggle alongside expiry, score,
   failure threshold and delay. Compare System Manager and denied actors,
   invalid saves, concurrent edits, rollback and isolation. Verify the
   actual Desk flow in a browser.
3. **Policy consumers.** Bind settings to the selected site. Follow the
   source owners for cached reads, invalidation, login attempts, password
   scoring and session expiry. Replay custom and default settings across
   workers and sites. Before coding, extend observations to User password
   acceptance, cache eviction and active sessions after an expiry change.
   Preserve the approved PostgreSQL session revocation guarantee.

   Review each item separately. The first two follow the direct document
   read in Frappe's login tracker. They need no new settings cache.

   - **3a. Login attempt limit.** Change only how the tracker obtains
     `allow_consecutive_login_attempts`. Hold the delay at its default.
     Compare the native failure sequence at limits 1, 0 and the default
     across two sites. Confirm the limit in isolation before coding since
     the earlier probe also changed the delay.
   - **3b. Retry delay.** Hold the limit fixed and verify when another
     attempt becomes possible after changing `allow_login_after_fail`.
   - **3c. Settings cache consistency.** Verify request reuse and fresh
     reads after a committed save across workers. Keep invalidation with
     any shared cache it protects. Check rollback and site isolation.
   - **3d. Password policy toggle.** Verify User password acceptance with
     the policy enabled and disabled at the default score.
   - **3e. Minimum score.** Hold the policy enabled and vary only the score.
   - **3f. New sessions.** Compare initial cookie and stored session expiry.
   - **3g. Existing sessions.** Compare resume after an expiry change on
     a cache hit and after eviction. Retain the revocation guarantee.

**Future setup wizard.** Move the initial time zone choice to site setup
as in Frappe's setup_wizard.py. Then remove the temporary first-save
exception from the System Settings form. Keep existing site values intact
and verify read-only behavior on both new and configured sites.
