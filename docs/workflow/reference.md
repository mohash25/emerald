# Trace the pinned reference

[Workflow index](../AGENT_WORKFLOW.md)

## Reference and implementation

Frappe parity is the first acceptance gate for every framework slice. Trace
where Frappe establishes context and owns each decision before choosing the
Go interface. For example, Frappe binds the site at the request boundary and
its share handlers use that binding. Once an Emerald handler selects a
site-bound service, use that binding as the source of site context for
operations that open their own transaction. Avoid passing the same site
separately and rechecking it in those operations. Verify the binding at the
boundary where the site and service are paired.

For every framework slice, follow the pinned Frappe source and native oracle
for naming, domain and DocType definitions, ownership of behavior, business
rules and observable results. Before implementation, trace the relevant
source from definitions and install or sync through storage, lifecycle and
normal entry points. Keep Emerald's implementation within the approved
stack and boundaries in SPEC.md.
Check package boundaries, file placement and file names in that trace.
Keep the upstream behavior owner's name recognizable in the Go tree.
Use docs/SOURCE_MAP.md to record the correspondence when the language
or approved stack calls for a different internal layout.

Before presenting a candidate, verify the architecture against the pinned
source and verify observable behavior in the native oracle. The coordinator
owns these checks throughout the project. Any architecture or behavior
difference beyond SPEC.md needs explicit approval and an entry in
the relevant [compatibility page](../COMPATIBILITY.md). A runtime match alone cannot close an architecture gap.
Close discovered mismatches in the current slice before advancing. Record
the source entry points for the architecture check and the separate oracle
results for the behavior check.

Verify the frozen reference once per session before first source inspection;
reuse that result unless the archive, lock or extracted source changes.
Use python3 tools/check_reference.py. On a fresh clone, restore the archive
and configure the native runtime using reference/README.md. The approved
native oracle may read the installed interpreter, dependencies and pinned
Frappe checkout from the configured bench. Keep its sites, processes and
data under Emerald's .cache/reference and leave the original bench's
sites, services and data alone.
The oracle is framework-only; source review is not runtime parity.
