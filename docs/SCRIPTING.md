# Runtime scripting

## Confirmed

Runtime-editable framework scripts use JavaScript executed by Goja, with an
easy Emerald SDK. Python compatibility is excluded. This preserves scriptable
framework use cases without requiring Python application execution.

## Design pending

D0 must define Goja and JavaScript version pins, supported runtime features,
SDK API and context model, mapping from Frappe app paths and hooks, patch
dispatch, job/report/controller entry points, and execution isolation. Review
resource limits, cancellation, host capabilities, data access and multi-tenant
boundaries. No Goja package version, SDK interface or isolation implementation
is approved by the language choice alone.

Frappe migration and extension conventions are summarized in
[FRAPPE_CONVENTIONS.md](FRAPPE_CONVENTIONS.md). Internal proposals are in
[ARCHITECTURE.md](ARCHITECTURE.md); the confirmed stack is in [SPEC](../SPEC.md).
