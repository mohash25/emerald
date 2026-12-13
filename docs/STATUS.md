# Handoff

Workflow optimization committed as 7a73e2b. Use Luna/Sol, medium or lower by
default; no Astra. Higher effort requires a demonstrated blocker and clear
benefit. Reuse unchanged contracts and test inputs; keep independent review
and candidate-specific commit approval.

M1-A was committed as `0e25ce9` after nine black-box tests, offline lock
validation and live read-only Docker preflight passed with Compose 5.0.0 on
linux/amd64. The Docker oracle still needs startup validation.

The user accepted D0 for native reference setup and approved M1-B with
the installed bare-metal Python environment and pinned Frappe source. The native
lifecycle and two-site fixture are in tools/reference.py and tools/reference_fixture.
Both sites passed native acceptance before and after a full reset. The reset
rotated all five credentials, and the reference services stopped cleanly after
the checks. See reference/README.md for commands and docs/COMPATIBILITY.md for
the observed runtime. M1-B was committed as `42270c5`.

M1-C is the standalone `tools/refcheck/` Go module. Formatting, tests and vet
passed, and the pinned Go toolchain built the checker. Two native Frappe ping
captures matched, and the checker reported a deliberate status mismatch.
M1-C was committed as `447cf25`.

The first M2 slice adds the root Emerald Go module and `internal/metadata`.
The raw DocType reader and writer round-tripped the pinned Frappe ToDo definition
and preserved its distinct field orders. Tests also checked unknown properties,
missing and null values, and exact numbers. DocType errors identify the operation
and JSON location and preserve their causes for callers. M2 commit approval is
tracked in the session. Effective metadata and later feature engines require
separate decisions.
