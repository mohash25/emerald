# Handoff

The coordinator implements directly using GPT-6.2 Sol, with medium effort or
lower by default. Sub-agents are disabled. Independent review is user-requested.
Reuse unchanged contracts and test evidence. Each commit still requires approval
for its exact candidate.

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

The Emerald-owned Desk specification was committed as `dc18a2c`. The first
browser slice serves `/desk` from the loopback demo. Sign in to create and open
Demo Task and Demo Note records using the same metadata-driven renderer.
Chrome exercised both forms against the compiled demo with the Frappe reference
files hidden. See [README](../README.md#run-the-local-doctype-demo) for startup
and [COMPATIBILITY](COMPATIBILITY.md#emerald-desk-generated-forms) for the evidence.

The next authoring slice lets an authorized actor define a regular DocType in
the browser and use its generated form. See [PLAN](PLAN.md#m5-browser-slices)
for the acceptance outline.
