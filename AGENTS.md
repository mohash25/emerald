# Emerald project instructions

Read this file and docs/STATUS.md first. SPEC.md owns approved scope/stack;
docs/PLAN.md owns milestone plans. Read other documents only for the task.

## Project rules in priority order

1. **Frappe parity comes first.** Verify both architecture and observable
   behavior against the pinned source and native oracle for every framework slice.
2. **Every step must be atomic.** Plan, implement and review one independently
   testable outcome at a time. Split independent changes before starting work.
   Keep required tests and parity evidence with the change. If splitting would
   break correctness, explain why the pieces must stay together. Stop for user
   review after each step before starting the next.

## Authority

Use existing user decisions; do not ask again for approved work. Foundation and
M1-A are approved; detailed engines and later milestone plans need their own
decisions. The user prioritizes reducing time/token overhead. This workflow
implements that instruction. Every atomic commit still needs candidate-specific
user approval. Only the coordinator stages/commits. No unauthorized source repin,
dependency adoption, deployment, destructive action, remote or branch change.

## Minimal workflow

Follow docs/AGENT_WORKFLOW.md. Read the current handoff at the start of
STATUS and only the relevant historical sections. GPT-6.3 Astra Medium
coordinates, plans, traces Frappe, manages evidence and verifies parity.
Independent review uses Astra Medium only on request. Git coordination
uses Astra Low. Only the coordinator may stage or commit.

Classify implementation during planning. Use GPT-6 Luna Low for simple
work, Luna Medium for complex work and GPT-6.2 Sol Medium for difficult
work. Run one separate Codex CLI implementation session at a time via
tools/agent_run.py. No parallel agents or built-in sub-agents. Keep one
writer. Obtain explicit user approval before changing model or effort,
including for Git. Never switch automatically. Diagnose repeated failures
before retrying. Reuse an existing approval for the exact authorized work.

Record NOT_APPLICABLE for workflow/docs/setup with no
changed Frappe behavior or parity contract. Reuse source contracts and
checks when their inputs remain identical.

Run required checks once per exact candidate. A complete intended working tree
may be tested directly; isolate partial candidates or conflicting workspace
changes. Include untracked files, deletions, symlinks and modes in the manifest.
Material edits invalidate affected results; preserve unaffected evidence with
its input identity. FAIL/BLOCKED prevents readiness. Before an approved commit,
verify unchanged base and the ENTIRE staged delta against the approved manifest.
Update STATUS for meaningful progress/handoffs; COMPATIBILITY when framework
behavior or parity evidence changes. Do not create documentation review loops.

## Reference and implementation

Frappe parity is the first acceptance gate for every framework slice. Trace
where Frappe establishes context and owns each decision before choosing the
Go interface. For example, Frappe binds the site at the request boundary and
its share handlers use that binding. Once an Emerald handler selects a
site-bound service, use that binding as the source of site context for
operations that open their own transaction. Avoid passing the same site
separately and rechecking it in those operations. Verify the binding at the
boundary where the site and service are paired.

For every framework slice, follow the pinned Frappe source and native oracle
for naming, domain and DocType definitions, ownership of behavior, business
rules and observable results. Before implementation, trace the relevant
source from definitions and install or sync through storage, lifecycle and
normal entry points. Keep Emerald's implementation within the approved
stack and boundaries in SPEC.md.
Check package boundaries, file placement and file names in that trace.
Keep the upstream behavior owner's name recognizable in the Go tree.
Use docs/SOURCE_MAP.md to record the correspondence when the language
or approved stack calls for a different internal layout.

Before presenting a candidate, verify the architecture against the pinned
source and verify observable behavior in the native oracle. The coordinator
owns these checks throughout the project. Any architecture or behavior
difference beyond SPEC.md needs explicit approval and an entry in
COMPATIBILITY. A runtime match alone cannot close an architecture gap.
Close discovered mismatches in the current slice before advancing. Record
the source entry points for the architecture check and the separate oracle
results for the behavior check.

Verify the frozen reference once per session before first source inspection;
reuse that result unless the archive, lock or extracted source changes.
Use python3 tools/check_reference.py. On a fresh clone, restore the archive
and configure the native runtime using reference/README.md. The approved
native oracle may read the installed interpreter, dependencies and pinned
Frappe checkout from the configured bench. Keep its sites, processes and
data under Emerald's .cache/reference and leave the original bench's
sites, services and data alone.
The oracle is framework-only; source review is not runtime parity.
Preserve unknown metadata, raw/effective distinctions, Frappe paths and patches.
During development, verify model changes on a fresh site. Add compatibility
migrations for an earlier Emerald schema only when the user identifies
existing data that must be kept. Preserve Frappe's app migration contracts
as framework behavior.
Use explicit site/actor/transaction context, permission-aware reads, parameterized
SQL and exact decimals where required. Go/Gin/PostgreSQL application code and
JavaScript/Goja SDK; no Python product compatibility. Python reference tooling
is separate. Follow approved coding standards; avoid empty layers.
After Go exists: gofmt changed files, go test ./..., go vet ./..., and relevant
integration/differential/race checks. Required failures cannot be waived for speed.
