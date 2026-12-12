# Compatibility evidence

Target: pinned Frappe Framework behavior in Go/Gin/PostgreSQL. ERPNext is
excluded. Statuses: missing, source-reviewed, implemented, differential-verified.
Runtime verification applies only to scenarios with recorded provenance.

| Capability | Status | Evidence / gate |
| --- | --- | --- |
| Frozen source pin | source-reviewed | lock, snapshot and check_reference.py |
| Upstream PostgreSQL implementation | source-reviewed | frappe/database/postgres/ and commands/site.py; experimental notice |
| Controlled framework-only oracle | missing | M1 |
| Raw metadata | missing | M2 |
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

The source archive does not pin runtime dependencies, service images, settings or
oracle data. Never reuse the original bench. Keep source expectations separate
from runtime differential evidence, explain normalizations and retain meaningful
differences.
