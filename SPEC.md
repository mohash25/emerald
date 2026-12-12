# Emerald product specification

## Approved scope and stack

Reimplement the pinned Frappe Framework at v16.61.0,
commit `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5`. ERPNext is excluded:
no dependency, installation, business modules or parity work.

- Go backend with Gin; PostgreSQL application database, one database per site.
- Reuse pinned Frappe Desk and preserve browser/UI contracts.
- Preserve Frappe app/site/path and `patches.txt`/model-sync migration behavior;
  do not replace the public contract with generic numbered SQL migrations.
- Redis cache and job queues; Go workers with Frappe-observable queue and
  scheduler behavior. Python RQ wire/payload interoperability is not required.
- Socket.IO realtime; local public/private file storage; self-hosted Linux with
  Docker Compose.
- JavaScript through Goja for runtime scripting, exposed through an easy Emerald
  SDK. Python compatibility is excluded.
- Tenant administrators may author scripts; different tenants are mutually
  untrusted. The execution isolation design must reflect this requirement.
- Search, email, reports, templates/PDF, all pinned framework capabilities and
  engineering/operations tooling remain in scope.

Exact client/library and service versions, feature engines, Goja/SDK pins and
isolation implementation, CI host, and remote hosting are unselected. Production
site capacity is unspecified. Template approaches must be compared before
selection. No remote exists. Source
lock pins upstream source only; it is not a runtime environment pin.

## Design and delivery authority

The technologies and scope above are approved. Detailed architecture,
coding-standard choices, dependencies/versions, execution design and milestone
plans are proposals. Review them in D0, then obtain explicit design approval.
Obtain approval of each concrete milestone plan before Go implementation;
accept milestone results before advancing. See [PLAN](docs/PLAN.md),
[ARCHITECTURE](docs/ARCHITECTURE.md), [CODING_STANDARD](docs/CODING_STANDARD.md),
and [SCRIPTING](docs/SCRIPTING.md).

The authorized bootstrap cleanup/setup was committed as `0c2c428`. It did not
authorize D0 approval or framework implementation. Future commits need explicit
approval after the exact candidate and evidence are presented.

## Compatibility evidence

The source snapshot is frozen under `reference/frappe/`; verify it with
`python3 tools/check_reference.py` before upstream inspection. Runtime
dependencies, image digests, settings and oracle fixtures remain unpinned.
Use an isolated framework-only oracle, never the original bench. Distinguish
source review from runtime differential evidence and document meaningful
differences. See [COMPATIBILITY](docs/COMPATIBILITY.md),
[FRAPPE_CONVENTIONS](docs/FRAPPE_CONVENTIONS.md) and [SOURCE_MAP](docs/SOURCE_MAP.md).
