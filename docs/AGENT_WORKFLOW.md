# Agent workflow

## Execution and approvals

Use the model allocation in [AGENTS.md](../AGENTS.md). The coordinator
does the source trace, planning, native oracle and final verification in
one session. Keep parallel and built-in agents disabled. Use one writer
at a time. A requested independent review runs separately, read-only.

Before launching a writer, name one observable change, its acceptance
check, the expected files and what stays out. If two changes can pass
independently, split them. Keep the tests and parity evidence with the
behavior. Explain any dependency that makes a smaller change unsafe.

Give the writer only that slice. If a new prerequisite emerges, stop
expanding the diff and isolate the prerequisite first. Keep corrections
within the original acceptance check. Verify the slice and stop for
review before starting another. Do not launch a separate writer just
to restate existing evidence or add an unused abstraction.

Classify the feature before implementation. Propose the exact model and
effort with scope and acceptance criteria. Obtain explicit user approval
before any change, including a different effort on the same model.
A previous approval applies only within its authorized scope. Record the
decision in the brief. If unavailable, report the blocker. Never fall back
or escalate automatically.

| Tier | Selection guide |
| --- | --- |
| simple | Local change following an established pattern with clear tests |
| complex | Multiple layers, transactions, hooks, permissions, cache invalidation or concurrency |
| difficult | Unresolved interacting invariants or repeated implementation failures after diagnosis |

After a failed attempt, batch concrete findings into one focused correction
brief. If the problem recurs, stop the retry loop. Check the contract,
fixture, skipped tests, environment and task decomposition. Fix the cause.
When the implementation itself is the blocker, propose Luna Medium or
Sol Medium with the evidence, remaining work and expected benefit.
Wait for approval. Keep the same feature ID across attempts.

## Implementation handoff

Use a short brief with the base commit, approved scope and tier, relevant
paths and contract sections, native observations and approved differences,
fixture paths, required checks and exclusions. Include setup for live
acceptance tests early. Reuse unchanged evidence. Avoid full history,
repeated source dumps and routine progress summaries. The coordinator
owns PLAN, STATUS, COMPATIBILITY and final evidence.

From the repo root, start a feature once at planning time. Run the
implementation command only for the approved tier. This example assumes
explicit approval for complex implementation.

```sh
python3 tools/agent_usage.py "$feature" start
python3 tools/agent_run.py "$feature" --approved-tier complex < "$brief"
```

The launcher maps tiers to exact CLI settings, supplies the implementer
instructions from the role file, and runs a single ephemeral workspace
session. The tier flag records the coordinator's selection. It cannot
establish user consent. The local lock serializes launcher invocations
in this checkout. Other sessions must respect the same one-writer rule.
An exit code alone never establishes feature acceptance.

Use focused checks during implementation, exercise risky boundaries
early and recheck affected behavior after fixes. Preserve the final
mandatory checks and source and runtime verification below. Never count
skipped integration tests as coverage. Run independent review only when
requested. Bring concrete failures back to the same reviewer as a delta.

## Git coordination

After the user approves the exact candidate, use the same coordinator
identity at the approved Git effort. If a change to Astra Low needs
approval, request it alongside candidate approval. Verify the selected
effort before staging. Do not start a parallel Git agent or silently
change the current conversation. Use deterministic Git and hash checks
for step 7 below. Resume Medium only with authorization.

## Feature measurements

Use a unique, non-sensitive feature ID. The standard-library tools require
Python 3.11+ and POSIX file locking. They keep only selected metadata in
the ignored `.cache/agent-usage/features.jsonl`. No raw CLI output or
brief is saved by these tools. A started implementation counts even if
the process fails. A verification pass is a coordinator verdict on one
candidate, including a failed or blocked verdict. Record it once.

```sh
python3 tools/agent_usage.py "$feature" verify PASS "$fingerprint"
python3 tools/agent_usage.py "$feature" report
python3 tools/agent_usage.py "$feature" complete "$fingerprint"
```

Use FAIL, BLOCKED or NOT_APPLICABLE as defined below. Record completion
only for the verified candidate. Use `abandon` for discontinued work.
Elapsed time runs from planning start to recorded completion, including
waits. Keep independent Git approval separate. These records never
authorize staging, commits, model changes or parity exceptions.

When attributable JSONL exists, import it before completion.

```sh
python3 tools/agent_usage.py "$feature" import-run coordinator "$run_id" \
  --model gpt-6.3-astra --effort medium < "$run_jsonl"
```

The other import roles are reviewer and git. Confirm
the actual model and effort. Import distinct, non-overlapping runs once,
never an entire shared conversation. Implementation attempts are automatic.
Use `complete ... --full-coverage` only when every run through completion
is accounted for. Otherwise totals remain partial. Unknown counters stay
null. Uncached input subtracts cached input. Total tokens add input and
output once. Reasoning and cached tokens are already included.

Compare completed features of similar complexity by attempts, verification
passes, elapsed time and measured usage. Include corrections and track
abandoned work separately. Review the first ten comparable features before
tuning tiers. Keep observed Plus allowance information separate from token
counts. Never infer subscription cost or savings from raw tokens.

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
