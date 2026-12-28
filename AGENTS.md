# Emerald project instructions

## Project rules in priority order

1. **Frappe parity comes first.** Verify architecture against pinned source
   and behavior against the native oracle. Resolve mismatches before advancing.
   Differences beyond SPEC.md require explicit approval and recorded evidence.
2. **Every step must be atomic.** Deliver one independently testable outcome
   with its checks. Split independent changes. Explain inseparable work.
   Stop for user review after each step.

## Read by task

Read this file and [current handoff](docs/STATUS.md) first. Then use the
relevant procedure in [workflow](docs/AGENT_WORKFLOW.md) and only the
required sections of the [roadmap](docs/PLAN.md), active gate, [evidence
index](docs/COMPATIBILITY.md) and [source map](docs/SOURCE_MAP.md).
Use archive material only to resolve historical questions. Expand context
whenever decisions, exceptions, dependencies or acceptance criteria are unclear.

[SPEC.md](SPEC.md) owns approved scope and stack. Honor prior approvals.
Detailed engines and later plans need their own decisions. No unauthorized
repin, dependencies, deployments, destructive actions, remote or branch changes.

## Roles and approvals

GPT-6.3 Astra Medium coordinates, plans, traces and verifies. Independent
review uses Astra Medium only on request. Git coordination uses Astra Low.
Classify before implementation. Use GPT-6 Luna Low for simple work, Luna
Medium for complex work and GPT-6.2 Sol Medium for difficult work.
Require explicit approval for model or effort changes including Git.
Never switch automatically. Diagnose failures before retrying.

One writer at a time. No parallel or built-in sub-agents. Implement in a
separate Codex CLI session via `tools/agent_run.py`. Follow the
[implementation rules](docs/workflow/implementation.md).

## Required checks

For framework work follow the [reference procedure](docs/workflow/reference.md)
before implementation. Run `python3 tools/check_reference.py` before first
source inspection per session and repeat if inputs change. Keep oracle sites,
services and data under `.cache/reference`. Leave the original bench untouched.

Follow [verification](docs/workflow/verification.md) for every candidate.
Reuse unchanged evidence by input identity. Run gofmt on changed Go files,
`go test ./...`, `go vet ./...` and relevant integration, differential and
race checks for Go changes. FAIL or BLOCKED prevents readiness.
Record NOT_APPLICABLE for workflow, documentation or setup changes without
framework behavior or parity contract changes.

Only the coordinator may stage or commit. Each commit needs explicit
candidate-specific approval. Verify the base and entire staged delta against
the approved manifest using the [commit procedure](docs/workflow/commit.md).
