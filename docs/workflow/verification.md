# Verify the candidate

[Workflow index](../AGENT_WORKFLOW.md)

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
   beyond SPEC.md or get explicit approval and record it in the relevant compatibility page.
   If the user requests independent review, use the diff, manifest and
   concise evidence. A revision gets a new manifest and fingerprint, and
   any affected checks run again.

## Evidence and handoff

Report PASS, FAIL, BLOCKED or NOT_APPLICABLE, actual commands/results, and
external fixtures. Keep detailed logs outside the conversation; link them.
Replace [STATUS](../STATUS.md) at meaningful handoffs. Keep it to 20–30
lines and leave old handoffs in Git. Update the relevant domain page when
behavior or parity evidence changes. Link new pages from the
[evidence index](../COMPATIBILITY.md).
Write observed results before final freeze; put final fingerprint-bound check/
review verdicts in the session evidence. Do not edit the candidate merely to
replace “review pending” with “review passed” and restart review.
Do not create progress diaries, duplicate decision documents or a bespoke review
harness for small tasks. Keep one active review snapshot; discard superseded
agent-generated snapshots once no agent uses them. Never delete user artifacts.

A required failure or missing prerequisite blocks readiness. For the final
approval and staged checks see [commit coordination](commit.md).
