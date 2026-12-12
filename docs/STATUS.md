# Handoff

Priority: fix orchestration cost before resuming implementation. The user
requested a much simpler workflow after M1-A consumed excessive time/tokens,
with a 20x efficiency target. This is a target, not a measured improvement.

The workflow update uses conditional behavior verification, routine medium
effort, direct coordinator handling of small docs/config edits, one independent
review per commit, batched fixes and focused rechecks. Unchanged source contracts
and check results may be reused with their input identity. Required tests and
candidate-specific user commit approval remain. Models are Luna/Sol only; Astra
is forbidden. Medium or lower is the default effort. Announced Sol/high is an
exception requiring a demonstrated blocker and clear benefit, not a risk label.

M1-A implementation is parked, uncommitted, in separate working-tree changes:
image lock, reference-only preflight/test utilities and associated design/docs.
Its last reviewed candidate was 5748a266ed729803099393e3ed5f28dddf9fedf4e6fffce5409c76a19599fce0.
Nine tests, offline validation and live read-only Docker preflight passed on
that snapshot. These are preflight results, not oracle/framework parity.
The workflow update changes STATUS, so do not reuse that candidate fingerprint
for a later commit; freeze the intended M1-A delta again and reuse only evidence
whose inputs are unchanged.

Approved foundation: modular Go, explicit site/actor/transaction context,
coding standard and M1-A. Detailed engines, complete D0 and M1-B/C remain
unapproved. No commit approval has been given for M1-A or this workflow fix.
Do not combine the parked implementation into the workflow commit.
