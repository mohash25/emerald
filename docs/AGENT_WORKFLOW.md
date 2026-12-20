# Agent workflow

User priority: a large project needs short feedback loops and controlled usage.
Use approved task scope and existing decisions. Commit approval remains separate.

## Implementation and review

The coordinator implements directly using GPT-6.2 Sol, with medium effort or
lower by default. Keep sub-agents disabled. Perform independent review only when
the user requests it. The coordinator verifies changed Frappe behavior or
parity contracts, including changes in documentation or test tooling.
Announce higher effort only for a demonstrated blocker with clear expected
benefit. Never silently change models or automatically escalate effort.

## Cost controls

- Keep the task scope and acceptance checks concise. Reuse the existing
  Frappe contract at the same source pin when behavior is unchanged.
- One writer at a time. Avoid speculative research, extra engines,
  generalized tooling or tests beyond the approved acceptance needs.
- Verify source integrity once per session before upstream inspection. Recheck
  after reference changes; do not repeatedly scan the same frozen 5,777 files.
- Run required checks once per candidate. Only missing or invalidated checks run
  again. A requested review uses recorded evidence and independently reproduces
  concrete cases where needed.
- Batch all review findings into one response. After fixes, the same reviewer
  checks the correction delta and affected tests, confirms other candidate
  content is unchanged, and binds a new verdict to the new fingerprint.
  Do not restart broad reviews or rediscover the unchanged source contract.
- After one correction round, diagnose recurring failures and check scope. Fix
  required defects and report failed checks accurately.
- Aim for a reviewable routine candidate in a few minutes. At five minutes,
  report a concrete blocker or reduce optional scope.

## Commit lifecycle

1. Confirm approved scope and milestone authority.
2. For each framework slice, establish or reuse the pinned Frappe contract
   before implementation. Trace the names, domain definitions, installation or
   model sync, persistence, lifecycle and business rules relevant to the
   feature. Record source entry points, oracle scenarios and permitted
   normalizations. For workflow-only changes, mark verification NOT_APPLICABLE
   and record why.
3. Implement the smallest useful slice with the expected error handling.
4. Freeze base plus complete candidate, including untracked paths, deletions,
   exact bytes and Git modes/symlinks. Fingerprint SHA-256 over canonical sorted-key
   JSON `{base, files}`, with lexicographic paths/status/mode/content hashes.
   A complete intended working tree can serve as the test materialization if
   its identity is checked before/after and external fixtures are declared.
   Isolate partial candidates and unrelated workspace changes; do not test omitted code.
5. Ensure applicable checks ran once. Reuse results only when their code, configuration,
   fixtures and environment inputs remain unchanged; record that identity.
   Runtime code changes require affected tests again. Pure prose changes require
   documentation checks, not rerunning unchanged runtime tests. A required
   unavailable oracle is BLOCKED. Source observations never establish parity.
6. Check the implementation's structure and ownership of behavior against
   the source contract, and compare observable outcomes with the oracle.
   Record both results before requesting approval. Resolve any discrepancy
   beyond SPEC.md or get explicit approval and record it in COMPATIBILITY.
   If the user requests independent review, use the diff, manifest and
   concise evidence. A revision gets a new manifest and fingerprint, and
   any affected checks run again.
7. Present the exact candidate, subject, checks and gaps. Obtain explicit user
   approval before each atomic commit. Only the coordinator stages/commits, after
   verifying unchanged base and entire staged delta against that candidate.
   A changed candidate needs renewed approval; silence is not approval.

## Evidence and handoff

Report PASS, FAIL, BLOCKED or NOT_APPLICABLE, actual commands/results, and
external fixtures. Keep detailed logs outside the conversation; link them.
STATUS changes at meaningful task/milestone handoffs. COMPATIBILITY changes when
framework behavior or parity evidence changes, not for every tooling/prose edit.
Write observed results before final freeze; put final fingerprint-bound check/
review verdicts in the session evidence. Do not edit the candidate merely to
replace “review pending” with “review passed” and restart review.
Do not create progress diaries, duplicate decision documents or a bespoke review
harness for small tasks. Keep one active review snapshot; discard superseded
agent-generated snapshots once no agent uses them. Never delete user artifacts.
