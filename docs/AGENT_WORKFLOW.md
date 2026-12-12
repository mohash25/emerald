# Agent workflow

User priority: a large project needs short feedback loops and controlled usage.
Use approved task scope and existing decisions. Commit approval remains separate.

## Routing and effort

| Work | Implementation | Independent review |
| --- | --- | --- |
| Docs/config/mechanical edits | Coordinator directly | Sol medium |
| Routine implementation | Luna medium | Sol medium |
| Frappe behavior or parity-contract changes | Luna medium | Sol medium; verifier for changed contracts |
| Difficult correctness blocker | Luna/Sol medium first | Announced Sol high only when its concrete benefit warrants the cost |

Route by effect, not file extension: parity-contract changes need a verifier even in documentation or test tooling. The configured defaults are Luna medium and Sol medium. No Astra models are permitted. Effort stays at medium or lower by default;
security labels and task categories do not automatically increase it. Only a
demonstrated blocker with clear expected benefit can justify announced Sol/high.
Use an explicit ad-hoc override in that exception; do not assume a prompt
overrides role-file settings. No silent fallback or automatic escalation. Coordinator defaults
remain Sol medium, standard speed. Lower concurrency alone does not save tokens.
Roles inherit parent permissions; write boundaries are workflow policy.

## Cost controls

- Send a task packet normally under 150 words: goal, exact paths, acceptance
  cases/checks, exclusions and evidence/contract references. Do not copy history.
  Add detail only when needed for correctness. Keep reports normally under 200 words.
- Routine tasks use at most one implementer call and one reviewer call initially.
  Docs/config need no implementer call. New/changed Frappe behavior or parity contracts add a verifier call;
  reuse its existing contract at the same source pin when behavior is unchanged.
- One writer at a time. No nested agents, speculative research, extra engines,
  generalized tooling or tests beyond the approved acceptance needs.
- Verify source integrity once per session before upstream inspection. Recheck
  after reference changes; do not repeatedly scan the same frozen 5,777 files.
- Coordinator ensures one required-check run per candidate, accepting implementer evidence when tested input identity matches. Only missing or invalidated checks run again. Reviewers consume actual
  recorded evidence and independently reproduce suspicious/critical cases;
  they do not automatically rerun the entire suite or re-hash unchanged baselines.
- Batch all review findings into one response. After fixes, the same reviewer
  checks the correction delta and affected tests, confirms other candidate
  content is unchanged, and binds a new verdict to the new fingerprint.
  Do not restart broad reviews or rediscover the unchanged source contract.
- After one correction round, recurring failures trigger coordinator diagnosis
  and a scope check, not more agents or speculative test expansion. Fix required
  defects; never label a failed check PASS or skip a required gate.
- Aim for a reviewable routine candidate in a few minutes. At five minutes,
  report a concrete blocker or reduce optional scope. Do not start another model
  merely to request progress. Record elapsed time and agent-call count briefly
  in the final task report; do not claim a measured speedup without evidence.

## Commit lifecycle

1. Confirm approved scope and milestone authority. Put the short task packet in
   the session; a separate task document is optional. Use the template when useful.
2. For changed Frappe behavior or parity contracts, obtain/reuse the independent source-derived
   contract before implementation. Record source pin, scenarios and permitted
   normalizations. Otherwise mark behavior verification NOT_APPLICABLE and why.
3. Implement the smallest useful slice. Finish acceptance checks and expected
   error handling before requesting review. Coordinator handles small edits;
   use the cheap implementation role for substantive code.
4. Freeze base plus complete candidate, including untracked paths, deletions,
   exact bytes and Git modes/symlinks. Fingerprint SHA-256 over canonical sorted-key
   JSON `{base, files}`, with lexicographic paths/status/mode/content hashes.
   A complete intended working tree can serve as the test materialization if
   its identity is checked before/after and external fixtures are declared.
   Isolate partial candidates and unrelated workspace changes; do not test omitted code.
5. Ensure applicable checks ran once, accepting matching implementer evidence. Reuse results only when their code, configuration,
   fixtures and environment inputs remain unchanged; record that identity.
   Runtime code changes require affected tests again. Pure prose changes require
   documentation checks, not rerunning unchanged runtime tests. A required
   unavailable oracle is BLOCKED. Source observations never establish parity.
6. Give one fresh independent reviewer the diff, manifest and concise evidence.
   The behavior verifier additionally checks changed framework behavior OR parity
   contracts, using existing evidence. Plain setup/docs affecting neither need no verifier.
   A revision gets a new manifest/fingerprint and affected checks. Reviewer
   independently checks the fix delta; unchanged analysis remains usable.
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
