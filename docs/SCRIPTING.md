# Runtime scripting — confirmed requirements and D0 proposal

## Confirmed

Use JavaScript through Goja and an easy Emerald SDK. No Python compatibility.
Tenant administrators may author server scripts, and different tenants are
mutually untrusted. Neither runtime selection nor SDK wrappers alone establish
a tenant isolation boundary.

## Proposed execution boundary — review and runtime proof pending

Run tenant-authored scripts outside the Gin/web and document-coordinator heaps.
Evaluate a Compose-managed pool of dedicated Go runner containers, one active
execution per runner, with fresh execution state and explicit CPU/memory/PID
limits. No Docker socket, host mounts, database credentials or raw Redis access
should be available to scripts. A Goja interruption timer alone cannot enforce
a hard memory boundary.

The coordinator owns the actor/site/transaction and grants a narrow execution
capability. Propose a versioned SDK broker for document and framework operations.
The broker derives identity from coordinator-issued execution context, never
from script-supplied tenant/user identifiers. Script failures, runner death,
timeout and cancellation must release resources and obey transaction rollback
and the pinned side-effect rules. Do not independently commit inside the runner.

This is an architecture proposal, not an isolation implementation or guarantee.
Select transport, capability validation, container hardening, resource policies,
per-tenant fairness, retry semantics and failure recovery through review and
adversarial tests before executing untrusted scripts.

## Proposed low-code interface

In Desk, select the DocType and event; Emerald supplies doc and an SDK context.
Keep app handlers addressable by logical dotted names. Decide server-file suffixes
and module loading explicitly so the pinned client-side DocType JS stays intact.

Candidate SDK areas: document lifecycle operations; permission-aware query
helpers; validation/errors; Redis jobs and schedules; reports; mail/files/realtime;
read-only actor context; logs; decimal and date helpers.
Exact function signatures, value conversion, permissions/capabilities, script
versions, reload behavior and supported JavaScript syntax remain unapproved.

Do not expose raw Go structs/connections as the SDK or give scripts independent
commit/rollback authority. Decimal/date conversion and error locations need
compatibility scenarios, not implicit JavaScript Number coercion.

## Required proof before adoption

Document mutation and rollback, denied access, cross-site identifiers/handles,
runner timeout/death, runaway allocation, CPU loops, blocked host callbacks,
after-commit effects, job retry and script-revision consistency, template helper
scope, nested hooks and cancellation. No such runtime tests have run.

Goja revision/toolchain pins must be resolved before its first approved integration.
Template language/engine remains a separate decision; see
[ARCHITECTURE.md](ARCHITECTURE.md).
