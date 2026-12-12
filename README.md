# Emerald

Emerald reimplements pinned Frappe Framework behavior with Go/Gin and PostgreSQL.
ERPNext is excluded. The approved scope and stack are in [SPEC.md](SPEC.md).

Current phase: D0 design review. Detailed architecture, coding standards,
libraries/versions, Goja SDK/isolation and milestone plans remain proposals.
No Go framework implementation is approved. Runtime scripting uses JavaScript
through Goja; its SDK and execution design are pending in [SCRIPTING](docs/SCRIPTING.md).

Read [STATUS](docs/STATUS.md) for handoff, [PLAN](docs/PLAN.md) for draft
milestones, [ARCHITECTURE](docs/ARCHITECTURE.md) for internal proposals,
[FRAPPE_CONVENTIONS](docs/FRAPPE_CONVENTIONS.md) and
[SOURCE_MAP](docs/SOURCE_MAP.md) for source notes, and
[AGENT_WORKFLOW](docs/AGENT_WORKFLOW.md) for task/commit controls.
The user authorized one complete bootstrap cleanup/setup candidate as a
coherent first commit, conditional on checks and review. The coordinator stages
and commits it; future commits require separate explicit approval.

The original bench remains untouched. Source artifacts are local; see
[reference README](reference/README.md) for preservation instructions.
