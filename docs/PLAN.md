# Delivery plan

## Approval state

D0 design review is the current phase. The stack and scope in SPEC.md are
approved; detailed architecture, coding-standard proposals, library/version
choices and milestone plans are not. This setup cleanup/bootstrap is separately
authorized as one coherent first commit, conditional on checks and review. No
Go implementation milestone is approved.

## D0: Design baseline

Review architecture, coding standard, dependency/version proposals, Goja/SDK/
isolation design, complete feature inventory, compatibility strategy and
milestone acceptance criteria. Keep approved stack choices in SPEC.md.
Resolve or explicitly defer each remaining choice. D0 is complete only after
explicit user approval; it does not approve M1.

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
5. **M5 — First Desk workflow.** Pinned Desk boot/session/CSRF, assets, metadata,
   methods and realtime integration. Cover login, list/form, edit/save and
   permission failures.
6. **M6 — Remaining framework and operations.** Separately planned slices for
   extensions/scripts, patches/install, jobs/scheduler, realtime, workflows,
   files, reports, printing, email, backup/restore, upgrades, search and templates.

These are draft boundaries, not approved acceptance plans or technology choices.
The entire pinned framework remains in scope. ERPNext remains excluded.
