# Compatibility evidence

Target: pinned Frappe Framework behavior in Go/Gin/PostgreSQL. ERPNext is
excluded. Statuses: missing, source-reviewed, implemented, differential-verified.
Runtime verification applies only to scenarios with recorded provenance.

| Capability | Status | Evidence / gate |
| --- | --- | --- |
| Frozen source pin | source-reviewed | lock, snapshot and check_reference.py |
| Upstream PostgreSQL implementation | source-reviewed | frappe/database/postgres/ and commands/site.py; experimental notice |
| Controlled framework-only oracle | implemented | Native M1-B acceptance below |
| Raw metadata | implemented | First M2 slice covers DocType JSON round trips |
| Effective metadata/customizations | missing | M4 |
| PostgreSQL schema synchronization | missing | M3 bounded case |
| Frappe patch/path conventions | source-reviewed | FRAPPE_CONVENTIONS.md; not implemented |
| Redis-backed Go jobs/scheduler | source-reviewed | Source contract only; no RQ wire compatibility required |
| Documents/transactions | missing | M3/M4 |
| Authentication/permissions | missing | M3/M4 |
| Resource/method APIs | missing | M3 resources; methods tracked separately |
| Multi-site isolation | missing | M3 |
| Desk | missing | M5 |
| Runtime scripting and SDK | missing | JavaScript/Goja selected; implementation and SDK/version/isolation pending |
| Jobs/realtime/workflows | missing | M6 |
| Files/reports/printing/email | missing | M6 |
| Install/migrate/backup/restore | missing | M6 |

The source archive pins framework source. M1-A records image-only linux/amd64
metadata in reference/runtime.lock.json. Native M1-B reads the installed
environment and pinned checkout while keeping sites, processes and data under
Emerald's reference cache. Keep source expectations separate from runtime
differential evidence, explain normalizations and retain meaningful differences.

## M1-A evidence and limits

Source integrity check passed for 5,777 files. Source observations: pyproject.toml requires Python >=3.14,<3.15; package.json requires Node >=24; Frappe CI references PostgreSQL 18.0; setup action installs redis-server without an exact server version; PostgreSQL support is experimental. The coordinator ran nine black-box tests, offline lock validation, whitespace/link checks and read-only Docker preflight successfully on an isolated candidate; Docker reported linux/amd64 and Compose 5.0.0. Final check and review evidence is supplied with the exact candidate fingerprint in the session. These verify preflight tooling, not framework runtime parity. No images were executed; M1-A does not run Frappe, Emerald or a differential scenario. Oracle/runtime parity remains unverified.

## Native M1-B evidence

Both sites passed the native checks before and after a full reset on Frappe
16.61.0 at `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5`, Python 3.14.10,
PostgreSQL 16.16 and Redis 7.0.15. The checks covered per-site PostgreSQL roles
and cross-site connection denial, HTTP ping and login, document and Redis cache
reads, public file routing, and HTTP 404 for an unknown host. A separate check
confirmed that the reset rotated the PostgreSQL superuser password and both
sites' database and administrator passwords.

Local provenance in `.cache/reference/provenance.json` records installed apps,
Python packages and fixture and settings hashes. These are native reference
observations. Emerald runtime parity still requires differential testing.

## M2 raw DocType evidence

The source-backed test round-trips the pinned Frappe
`frappe/desk/doctype/todo/todo.json`. Its `fields` array and `field_order` place
`allocated_to` differently. Emerald preserves both arrays independently.
The synthetic case also checks unknown top-level and nested field properties,
missing and null values, and numbers that exceed floating-point precision.
Formatting and JSON object-key order may change. This test covers the on-disk
definition. Effective metadata and runtime parity have their own acceptance
checks.

Run the source-backed test from the repository root after verifying the frozen
source:

```sh
EMERALD_M2_TODO_JSON="$PWD/reference/frappe/frappe/desk/doctype/todo/todo.json" go test ./...
```

## Current design work

Tenant-admin script authoring and mutually untrusted tenants are confirmed
requirements, not implemented isolation. Architecture/template choices remain
proposals. Reference integrity was checked for the pinned archive and 5,777
files. An independent source-derived template behavior contract is recorded in
ARCHITECTURE.md; it is not runtime evidence. The template evaluation ran no
engine, oracle or Emerald runtime cases. At preparation time, isolated checks
and final review had not run; see the fingerprint-bound session results for
current candidate status.
An earlier verifier quota failure is historical and does not replace the returned
contract.
