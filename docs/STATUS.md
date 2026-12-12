# Handoff

Workflow optimization committed as 7a73e2b. Use Luna/Sol, medium or lower by
default; no Astra. Higher effort requires a demonstrated blocker and clear
benefit. Reuse unchanged contracts and test inputs; keep independent review
and candidate-specific commit approval.

M1-A artifacts have passed nine black-box tests, offline lock validation and
live read-only Docker preflight (Compose 5.0.0, linux/amd64). Images are pinned;
the complete oracle, system packages, fixtures/settings and startup remain
unverified. Python utilities are reference/test tooling, not Emerald production.

The workflow commit changed no M1-A runtime/test inputs. The continued M1-A
candidate reuses that evidence; its exact manifest and review/commit decisions
are reported in the session. This handoff is not itself a commit approval.

Approved: modular Go foundation, explicit site/actor/transaction context,
coding standard and M1-A. Complete D0, detailed feature engines and M1-B/C
remain unapproved. Next implementation is the isolated framework-only oracle,
after explicit D0 approval and approval of a concrete M1-B plan. Never use the original bench.
