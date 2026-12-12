# Atomic task <ID> — <short goal>

Status: draft | approved-task | implementing | verifying | reviewing |
awaiting-user-commit-approval | committed | blocked

## Authority and scope

- Approved design/milestone and user decision reference:
- Goal and exclusions:
- Candidate base commit (or EMPTY for unborn repository):
- Exact permitted implementation paths:
- Proposed atomic commit message (not commit approval):
- Dependency/stack changes needing separate decisions:
- Task owner/model/effort:

## Independent behavior contract

- Verifier/model/effort:
- Pinned Frappe commit and reference integrity result:
- Scenario IDs, upstream files/symbols and fixtures/settings:
- Actor/site, actions, observable outputs/state/order:
- Allowed normalizations and explicitly approved differences:
- Required checks:
- Runtime parity applicability and blockers:

## Candidate and evidence

- Exact included paths/hunks (including untracked, deletions and symlinks):
- Content hashes and file modes, plus aggregate candidate fingerprint:
- Isolated baseline-plus-candidate materialization and exact blob verification:
- Declared external fixtures/reference archives/services:
- Preliminary workspace-only checks (not final evidence):
- Actual candidate-specific commands/results and evidence locations:
- Verifier verdict, fingerprint and limits:
- Fresh reviewer/model/effort, verdict, findings and fingerprint:
- Fix/reverification/re-review records:
- Remaining unrelated workspace changes:

## User commit decision

- Exact candidate and message presented:
- Purpose, actual checks, gaps and risk presented:
- Explicit user response/reference (leave blank until received):
- Scope approved and conditions:
- Any later changes requiring renewed approval:

## Commit result (coordinator only)

- Verify HEAD/base has not changed:
- Inspect ENTIRE staged delta; reject unrelated pre-staged paths:
- Verify staged content/modes equal the approved reviewed candidate:
- Commit hash:
- Committed paths:
- Remaining changes and next task:
