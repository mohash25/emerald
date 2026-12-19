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
