# Agent workflow

Start with [project rules](../AGENTS.md) and [current work](STATUS.md).
Open the procedure for your responsibility. Follow required checks even
when the initial context target is exceeded.

| Responsibility | Procedure | Initial context target in tokens |
| --- | --- | ---: |
| Coordinator | [Plan and hand off](workflow/planning.md) | 1,500 |
| Oracle scanner | [Trace source and run native cases](workflow/reference.md) | 2,500 |
| Planner | [Scope and approvals](workflow/planning.md) | 1,500 |
| Implementer | [Brief and checks](workflow/implementation.md) | 2,000 simple, 4,000 complex, expand as needed for difficult work |
| Behavior verifier or requested commit reviewer | [Evidence and candidate checks](workflow/verification.md) | 3,000 |
| Git coordinator | [Verify and commit](workflow/commit.md) | 800 |

Aim for 500–1,000 tokens of shared startup context. These are reading targets for instructions and background. Load relevant
code, tests, required evidence and unresolved dependencies as needed.
Use [measurements](workflow/measurements.md) to track completed work.
Run `python3 tools/check_docs.py` after documentation changes.
