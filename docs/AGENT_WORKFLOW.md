# Agent workflow

This applies to explicitly authorized setup/documentation and to implementation
after D0 and the specific milestone plan are approved. Setup authorization does
not authorize Go implementation. See SPEC.md for decisions and STATUS.md for the
current handoff.

## Roles and model policy

| Role | Configured model | Work |
| --- | --- | --- |
| coordinator | gpt-6.2-sol, medium | Owns scope, orchestration and user decisions. |
| behavior_verifier | gpt-6.2-sol, high | Independently derives pinned-Frappe behavior and verifies scenarios. |
| atomic_implementer | gpt-6-luna, high | Sole writer for one bounded approved task. |
| commit_reviewer | gpt-6.2-sol, high | Fresh independent review of the complete candidate and evidence. |

The project defaults use standard speed. Do not claim lower concurrency reduces
total usage. The coordinator may explicitly announce an Astra high verifier and
Astra xhigh reviewer for permissions, tenant isolation, transactions,
migrations, Goja isolation or complex parity. Role files set model fields, so
escalate using an explicit ad-hoc role with the same instructions; do not assume
spawn settings override them. The implementer escalates only after a concrete
blocker; the coordinator may assign Sol/high. If a model is unavailable, report
it before changing assignment. Never silently fall back.

Roles inherit parent permissions; role boundaries are workflow policy, not
separate sandboxes. Use one writer per task. No nested agents or agent commits.
Only independent read-only checks may run in parallel, and only over a frozen
candidate.

## Usage efficiency

Keep task packets concise and include relevant paths instead of the full chat or
historic docs. Reuse a behavior contract only for the same source pin and
unchanged behavior; extend scenarios when affected behavior changes. Prefer
deterministic comparisons and concise evidence summaries. Rerun checks when
candidate changes or failures make it necessary; obtain fresh independent review
for every changed candidate.

## Atomic task lifecycle

1. Confirm authority, exact paths, exclusions and checks. Use
   docs/templates/ATOMIC_TASK.md. Framework code requires approved D0 and
   milestone plan.
2. Before implementation, the behavior verifier independently records source
   paths, symbols/tests and acceptance scenarios. For docs/config work, runtime
   behavior can be NOT_APPLICABLE with a reason.
3. The atomic_implementer implements the bounded task within its assigned paths,
   including needed tests and documentation. The implementer reports changes,
   blockers and actual preliminary checks to the coordinator.
4. The coordinator freezes a complete base-plus-candidate manifest before final
   checks: base commit (or EMPTY), paths/status, exact content, modes, symlinks
   and deletions, including untracked files. Declare external fixtures, archives
   and services. Material edits require a new manifest and invalidate affected
   evidence.
5. Run required checks on an isolated materialization of the baseline plus
   exactly the candidate. Workspace checks are preliminary. Required FAIL or
   BLOCKED means no readiness claim; a required oracle unavailable at runtime is
   BLOCKED, not parity. After each implementation slice, record actual
   verification in docs/COMPATIBILITY.md and update docs/STATUS.md. Any exception
   needs explicit user approval.
6. Verifier checks the frozen candidate against the independent contract.
   Reviewer freshly inspects the complete candidate manifest and evidence,
   including scope, clarity, architecture and unapproved choices. A material
   edit requires fresh checks and both reviews.
7. Coordinator checks readiness and presents exact candidate, fingerprint,
   paths, proposed subject/body, actual checks, reports, limitations and gaps.
8. Approval rules: the user explicitly approved this bounded initial
   bootstrap/cleanup as one coherent first commit, conditional on the required
   checks and independent review. Once those gates pass, the coordinator does
   not ask for duplicate approval of that exact scope. This does not approve D0
   or implementation. Every later atomic commit requires its own explicit
   candidate-specific approval after presentation; silence is never approval.
9. After authorization, only the coordinator stages/commits and verifies the
   unchanged base and entire staged delta, including pre-staged paths, against
   the approved manifest and fingerprint. Reviewer does not stage or perform
   this post-approval staged-delta check. Any mismatch blocks commit and requires
   correction, fresh review and renewed approval. Commit once, report hash and
   remaining changes.

Fingerprint: SHA-256 over UTF-8 canonical JSON with sorted keys and lexicographic
paths; include base and each path's status, Git mode, content SHA-256, symlink
target or deletion. Fingerprint exact partial-staging blobs if used.

## Evidence

Report PASS, FAIL, BLOCKED or NOT_APPLICABLE per applicable check with actual
commands and evidence. Source review is not runtime proof. Do not claim skipped
scenarios passed. Keep compatibility status precise. A PASS applies only to the
executed scenarios.

No dedicated test harness is needed for this workflow. Review a focused diff and
repository status for docs/config changes; run checks required by the task and
approved plan.
