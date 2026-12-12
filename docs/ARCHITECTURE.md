# Architecture — design proposal

Approved external technologies and contracts are in [SPEC.md](../SPEC.md).
This document proposes internal structure only; D0 approval is pending.

## Proposed internal design

A modular monolith with explicit process roles for Gin web, Go workers,
scheduler and realtime. Possible responsibility areas include metadata,
documents, permissions, sites, schema/patch lifecycle, apps/extensions, jobs,
realtime, files and feature modules. These are not instructions to create empty
packages. HTTP and storage adapters should depend on application contracts;
domain behavior should not depend on Gin contexts or a particular client.
Composition belongs at executable boundaries. Avoid generic repositories,
global request/site state and premature service boundaries.

## Open design questions

Choose package boundaries and transaction ownership. Define database-per-site
provisioning, role/privilege management and pool lifecycle. Define framework
bootstrap separately from app patches/model sync. Map patches.txt dotted names
to JavaScript/Goja handlers without claiming Python execution compatibility.

Specify worker lifecycle and scheduler locking/tick/site state, Socket.IO process
topology, separate Redis cache/queue policy, storage permissions/backups,
configuration precedence, HTTP/session/CSRF boundaries, observability and
deployment operations. Review exact DB/Redis clients, realtime implementation,
template/search/PDF engines, CLI and CI tooling. None is selected by this draft.

Scripting and isolation decisions are tracked in [SCRIPTING.md](SCRIPTING.md);
Frappe external paths and migration notes are in
[FRAPPE_CONVENTIONS.md](FRAPPE_CONVENTIONS.md). No implementation is authorized
by this proposal.
