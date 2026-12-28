# Plan one slice

[Workflow index](../AGENT_WORKFLOW.md)

## Execution and approvals

Use the model allocation in [AGENTS.md](../../AGENTS.md). The coordinator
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

Use the [task template](../templates/ATOMIC_TASK.md) for a compact handoff.
Start [usage measurement](measurements.md) once at planning time.
For framework work, follow the [source trace](reference.md) and
[acceptance rules](../PLAN.md#how-to-decide-that-a-slice-is-done).
