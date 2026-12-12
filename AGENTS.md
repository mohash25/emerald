# Emerald project instructions

Start with this file and `docs/STATUS.md`, then read the task-relevant authority:
`SPEC.md` for approved scope and stack, `docs/PLAN.md` for draft milestones,
`docs/ARCHITECTURE.md` and `docs/CODING_STANDARD.md` for proposals, and
`docs/AGENT_WORKFLOW.md` plus `docs/templates/ATOMIC_TASK.md` for task controls.
Use `docs/FRAPPE_CONVENTIONS.md`, `docs/SOURCE_MAP.md`, and
`docs/COMPATIBILITY.md` when relevant.

## Authority and gates

`SPEC.md` is the authority for approved product scope and technology choices.
Architecture, coding details, library/version choices and milestone plans remain
proposals until explicitly approved. The user authorized one bootstrap cleanup
and setup candidate as a coherent first commit, conditional on checks and review;
this does not approve D0 or Go implementation. The coordinator stages/commits.
Framework coding requires approval of the design baseline and each milestone's
concrete plan; acceptance of a milestone result is required before advancing.
No dependency installation, branch change, remote setup, push, merge, release,
deployment, destructive database action or source repin is authorized here.

## Workflow

Use the configured `behavior_verifier`, `atomic_implementer`, and
`commit_reviewer` roles in `.codex/agents/`. The coordinator owns scope and
user communication. One implementation writer per atomic task; no nested agents
or agent commits.
Only independent read-only checks may run in parallel, and only over a frozen
candidate. Roles inherit parent permissions; their write boundaries are workflow
policy, not separate sandboxes. No silent model fallback. Read
`docs/AGENT_WORKFLOW.md` and use `docs/templates/ATOMIC_TASK.md`.

Freeze base plus complete candidate (including untracked paths, deletions,
modes and exact content) before final checks. Run checks on an isolated exact
candidate materialization and declare external fixtures/services. Required
FAIL/BLOCKED gates prevent readiness. A material edit invalidates affected
evidence and requires fresh independent review. After every implementation
slice, record actual verification in `docs/COMPATIBILITY.md` and update
`docs/STATUS.md`. Before commit, verify unchanged base and the entire staged
delta against the approved manifest. Commit approval
is candidate-specific; the approved bootstrap scope is the sole exception to
asking again for this first commit. Only the coordinator executes it.

## Reference and implementation

Before inspecting upstream source, run `python3 tools/check_reference.py`.
Treat `reference/frappe/` as frozen; preserve notices on copied material. Never
touch `/home/frappe/frappe-bench-v16` or its sites, databases, files or services.
The test oracle must be isolated and framework-only. Record source-derived
expectations separately from runtime-proven compatibility; skipped cases are
not passes. Keep raw/effective metadata separate, preserve unknown properties,
use explicit user/site/transaction context, permission-aware reads, parameterized
SQL and exact decimal handling where required. Follow the architecture actually
approved and avoid empty layers. Use JavaScript/Goja and the Emerald SDK for
scripting; Python compatibility is excluded. After Go exists, format changed
files and run `go test ./...` and `go vet ./...`, plus relevant integration,
differential and concurrency checks as applicable.
