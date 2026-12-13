# Emerald product specification

## Approved scope and stack

Emerald independently implements the architecture and framework behavior of
Frappe v16.61.0, commit `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5`.
DocTypes define metadata, document storage and forms. The site-scoped document
loader resolves metadata and hydrates records and child tables. A separate
permission engine checks record access and filters client-visible fields.
Document operations follow the reference lifecycle. ERPNext is outside the scope.

### Implementation boundary

Emerald owns the backend, browser UI, workers, scripts and operational tooling.
Use pinned Frappe source to understand contracts and an isolated Frappe instance
to compare behavior. Building, packaging, starting and using Emerald must work
without a Frappe checkout, installation or service. Frappe source, packages,
templates and compiled frontend assets belong only in reference and test tooling.

Match observable framework behavior, including public API names and payloads,
document lifecycle, permissions, and browser workflow steps and outcomes. Public
names such as `/api/method/frappe.desk.form.load.getdoctype` are compatibility
identifiers served by Emerald. Emerald uses its own browser components, styling
and branding. Obtain approval for intentional behavior differences and record
them in [COMPATIBILITY](docs/COMPATIBILITY.md).

### Stack

- Go backend with Gin; PostgreSQL application database, one database per site.
- Emerald-owned Desk implements metadata-driven forms and browser workflows.
  The browser stack and dependency versions are selected in the Desk plan.
- Preserve Frappe app/site/path and `patches.txt`/model-sync migration behavior;
  do not replace the public contract with generic numbered SQL migrations.
- Redis cache and job queues; Go workers with Frappe-observable queue and
  scheduler behavior. Python RQ wire/payload interoperability is not required.
- Socket.IO realtime; local public/private file storage; self-hosted Linux with
  Docker Compose.
- JavaScript through Goja for runtime scripting, exposed through an easy Emerald
  SDK. Python compatibility and Python in the Emerald production stack are excluded. Python is reference/test infrastructure only.
- Tenant administrators may author scripts; different tenants are mutually
  untrusted. The execution isolation design must reflect this requirement.
- Search, email, reports, templates/PDF, all pinned framework capabilities and
  engineering/operations tooling remain in scope.

Exact client/library and service versions, feature engines, Goja/SDK pins and
isolation implementation, CI host, and remote hosting are unselected. Production
site capacity is unspecified. Template approaches must be compared before
selection. No remote exists. M1-A pins only versioned linux/amd64 oracle image references in reference/runtime.lock.json. This is not a complete oracle lock: application dependencies, system packages, settings, fixtures and startup remain unpinned. The source lock remains source-only.

## Design and delivery authority

The technologies and scope above, modular Go foundation, explicit site/actor/transaction context and coding-standard foundation are approved. D0 is accepted for native reference setup and M1-B is approved. Detailed feature engines, libraries/versions, execution design and later milestone plans still need their own decisions.
Obtain approval of each concrete milestone plan before Go implementation;
accept milestone results before advancing. See [PLAN](docs/PLAN.md),
[ARCHITECTURE](docs/ARCHITECTURE.md), [CODING_STANDARD](docs/CODING_STANDARD.md),
and [SCRIPTING](docs/SCRIPTING.md).

The authorized bootstrap cleanup/setup was committed as `0c2c428`. It did not
authorize D0 approval or framework implementation. Future commits need explicit
approval after the exact candidate and evidence are presented.

## Compatibility evidence

The source snapshot is frozen under `reference/frappe/`; verify it with
`python3 tools/check_reference.py` before upstream inspection. Application dependencies, system packages, settings, oracle fixtures and startup remain unpinned. M1-A separately pins image metadata only; it does not establish an oracle runtime.
Use an isolated framework-only oracle. M1-B reuses the installed Python
environment and pinned Frappe checkout read-only, with project-owned sites,
processes and data. Distinguish source review from runtime differential evidence
and document meaningful differences. See [COMPATIBILITY](docs/COMPATIBILITY.md),
[FRAPPE_CONVENTIONS](docs/FRAPPE_CONVENTIONS.md) and [SOURCE_MAP](docs/SOURCE_MAP.md).
