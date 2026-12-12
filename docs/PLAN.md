# Delivery plan

## Approval state

M1-A is the only approved implementation task in progress. The user approved the modular Go foundation, explicit site/actor/transaction context and coding-standard foundation, plus M1-A image pin and read-only preflight. D0 as a whole, detailed engines and dependencies, and M1-B/M1-C are not approved. The bootstrap commit is complete.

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
5. **M5 — First Desk workflow.** Pinned Desk boot/session/CSRF, assets, metadata,
   methods and realtime integration. Cover login, list/form, edit/save and
   permission failures.
6. **M6 — Remaining framework and operations.** Separately planned slices for
   extensions/scripts, patches/install, jobs/scheduler, realtime, workflows,
   files, reports, printing, email, backup/restore, upgrades, search and templates.

These are draft boundaries, not approved acceptance plans or technology choices.
The entire pinned framework remains in scope. ERPNext remains excluded.

## M1 planning outline

M1-A is approved within the bounds below. M1-B and M1-C remain proposals and require separate concrete plans and approval before work:

- M1-A (approved, image preflight only): pin immutable linux/amd64 image references and validate lock/source binding. The preflight checks Docker CLI, Compose version and daemon platform; it does not pull/build/start images, test network access, install toolchains or claim oracle readiness.
- M1-B: build a framework-only oracle with newly generated test credentials,
  a dedicated fixture app, two sites, reproducible seed/reset and separate
  PostgreSQL/Redis/files/network resources. Do not reuse the original bench.
- M1-C: add a small Go standard-library HTTP capture/comparison harness using
  the proposed container toolchain. This may introduce the Go module for test
  tooling; it does not introduce the document engine. Capture source/runtime/
  scenario provenance and demonstrate detection of an intentional mismatch.

M1 acceptance must distinguish reference capture/comparator checks from genuine
Emerald-versus-Frappe runtime parity, which requires implemented Emerald behavior.
The isolated M1 oracle may support a later template evaluation, but does not
automatically authorize it; seek approval of that bounded evaluation plan first.
Two sites establish correctness cases, not production capacity. The concrete
module path, exact image/dependency pins and task boundaries need M1 review.
Each completed atomic task still needs independent verification/review and its
own user commit approval. No service or package has been installed for this draft.
