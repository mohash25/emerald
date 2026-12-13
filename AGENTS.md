# Emerald project instructions

Read this file and docs/STATUS.md first. SPEC.md owns approved scope/stack;
docs/PLAN.md owns milestone plans. Read other documents only for the task.

## Authority

Use existing user decisions; do not ask again for approved work. Foundation and
M1-A are approved; detailed engines and later milestone plans need their own
decisions. The user prioritizes reducing time/token overhead. This workflow
implements that instruction. Every atomic commit still needs candidate-specific
user approval. Only the coordinator stages/commits. No unauthorized source repin,
dependency adoption, deployment, destructive action, remote or branch change.

## Minimal workflow

Follow docs/AGENT_WORKFLOW.md. Use a short task packet, not the conversation.
The coordinator may directly handle documentation, configuration and mechanical
edits. Use atomic_implementer for substantive implementation. One writer at a
time; no nested agents or agent commits.
Use behavior_verifier only for new/changed Frappe behavior or a changed parity
contract. Record NOT_APPLICABLE for workflow/docs/setup with no such behavior.
Every commit gets one independent commit_reviewer. Batch all findings; use the
same reviewer for focused fix checks against a new fingerprint. Reuse unchanged
source contracts and check results when their inputs remain identical.
Only independent read-only work runs in parallel. Use Luna/Sol only; no Astra.
Default effort is medium or lower. Announce Sol/high only for a demonstrated
blocker where the expected benefit warrants the cost; risk labels alone do not
justify escalation. Never silently change models.

Run required checks once per exact candidate. A complete intended working tree
may be tested directly; isolate partial candidates or conflicting workspace
changes. Include untracked files, deletions, symlinks and modes in the manifest.
Material edits invalidate affected results; preserve unaffected evidence with
its input identity. FAIL/BLOCKED prevents readiness. Before an approved commit,
verify unchanged base and the ENTIRE staged delta against the approved manifest.
Update STATUS for meaningful progress/handoffs; COMPATIBILITY when framework
behavior or parity evidence changes. Do not create documentation review loops.

## Reference and implementation

Verify the frozen reference once per session before first source inspection;
reuse that result unless the archive, lock or extracted source changes.
Use python3 tools/check_reference.py. The approved native oracle may read the
installed interpreter, dependencies and pinned Frappe checkout under
/home/frappe/frappe-bench-v16. Keep its sites, processes and data under Emerald's
.cache/reference and leave the original bench's sites, services and data alone.
The oracle is framework-only; source review is not runtime parity.
Preserve unknown metadata, raw/effective distinctions, Frappe paths and patches.
Use explicit site/actor/transaction context, permission-aware reads, parameterized
SQL and exact decimals where required. Go/Gin/PostgreSQL application code and
JavaScript/Goja SDK; no Python product compatibility. Python reference tooling
is separate. Follow approved coding standards; avoid empty layers.
After Go exists: gofmt changed files, go test ./..., go vet ./..., and relevant
integration/differential/race checks. Required failures cannot be waived for speed.
