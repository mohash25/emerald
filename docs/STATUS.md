# Handoff

Current phase: D0 design review. Stack/scope selections in SPEC.md are approved;
detailed architecture, coding standard, libraries/versions and milestone plans
remain proposals.

The user authorized one coherent bootstrap cleanup/setup first commit, including
the full initial project baseline, conditional on exact-candidate checks and
independent review. The coordinator owns staging and execution. This approval
does not approve D0 or Go implementation. Future atomic commits need explicit
candidate-specific user approval.

No Go module or framework implementation exists. No runtime oracle or Emerald
parity tests exist. The source lock is source-only; runtime dependencies,
images/settings and oracle seed data still need pins. The original bench remains
outside scope and untouched.

Next: finalize reviewable D0 documents; seek design approval; then prepare an
M1 plan for approval before implementation.

Current retained authority: SPEC.md (scope/stack), PLAN.md (draft milestones),
ARCHITECTURE.md and CODING_STANDARD.md (proposals), SCRIPTING.md (confirmed
language and open runtime design), AGENT_WORKFLOW.md and templates/ATOMIC_TASK.md
(process), FRAPPE_CONVENTIONS.md and SOURCE_MAP.md (source notes),
COMPATIBILITY.md (evidence status).
