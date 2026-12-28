# Implement one slice

[Workflow index](../AGENT_WORKFLOW.md)

## Implementation handoff

Use a short brief with the base commit, approved scope and tier, relevant
paths and contract sections, native observations and approved differences,
fixture paths, required checks and exclusions. Include setup for live
acceptance tests early. Reuse unchanged evidence. Avoid full history,
repeated source dumps and routine progress summaries. The coordinator
owns PLAN, STATUS, COMPATIBILITY and final evidence.

From the repo root, the coordinator starts measurement once at planning time. Run the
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
mandatory checks and source and runtime [verification](verification.md). Never count
skipped integration tests as coverage. Run independent review only when
requested. Bring concrete failures back to the same reviewer as a delta.

## Implementation constraints

Use the [coding standard](../CODING_STANDARD.md) and the [approved scope](../../SPEC.md).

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
