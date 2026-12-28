# Compatibility evidence

Target: pinned Frappe Framework behavior in Go/Gin/PostgreSQL. ERPNext is
excluded. Statuses: missing, source-reviewed, implemented, differential-verified.
Runtime verification applies only to scenarios with recorded provenance.

## Evidence by domain

- **API** · [Site routing](compatibility/api/routing.md)
- **Authentication** · [Desk sessions](compatibility/auth/browser-sessions.md) · [Managed users and revocation](compatibility/auth/users.md) · [Default password policy and lockout](compatibility/auth/login.md) · [Idle expiry and cache](compatibility/auth/sessions.md) · [Configurable login limit](compatibility/auth/login-attempts.md)
- **Desk** · [Form metadata](compatibility/desk/forms.md) · [Forms and DocType authoring](compatibility/desk/authoring.md) · [Browser acceptance](compatibility/desk/browser.md) · [System Settings forms and saves](compatibility/desk/system-settings.md)
- **Document** · [Document and resource reads](compatibility/document/loading.md) · [Document creation](compatibility/document/creation.md) · [Resource lists](compatibility/document/lists.md) · [Resource updates and deletion](compatibility/document/saving.md) · [Child rows](compatibility/document/children.md) · [Link fields](compatibility/document/links.md) · [Single storage and reads](compatibility/document/singles.md)
- **Metadata** · [Raw definitions](compatibility/metadata/raw-doctypes.md) · [Schema synchronization](compatibility/metadata/schema.md)
- **Permissions** · [Role and field access](compatibility/permissions/roles.md) · [User Permissions and permission DocTypes](compatibility/permissions/user-permissions.md) · [Document shares](compatibility/permissions/sharing.md) · [Permission cache](compatibility/permissions/cache.md)
- **Realtime** · [Transport and live updates](compatibility/realtime/updates.md) · [Realtime revocation](compatibility/realtime/revocation.md)
- **Reference** · [Reference environments](compatibility/reference/baseline.md) · [Design scope](compatibility/reference/design.md) · [Cross-domain parity audit](compatibility/reference/audit.md)

## Coverage ledger

| Capability | Status | Evidence / gate |
| --- | --- | --- |
| Frozen source pin | source-reviewed | lock, snapshot and check_reference.py |
| Upstream PostgreSQL implementation | source-reviewed | frappe/database/postgres/ and commands/site.py; experimental notice |
| Controlled framework-only oracle | implemented | [Native M1-B acceptance](compatibility/reference/baseline.md) |
| Raw metadata | implemented | First M2 slice covers DocType JSON round trips |
| Effective metadata/customizations | missing | M4 |
| PostgreSQL schema synchronization | differential-verified (bounded) | Regular DocType creation and additive sync |
| Frappe patch/path conventions | source-reviewed | FRAPPE_CONVENTIONS.md; not implemented |
| Redis-backed Go jobs/scheduler | source-reviewed | Source contract only; no RQ wire compatibility required |
| Documents/transactions | differential-verified (bounded) | Named reads, child hydration and a read-only snapshot |
| Authentication/permissions | differential-verified (bounded) | Stored permissions, browser sessions, and the [User lifecycle replay](compatibility/auth/users.md) |
| Resource/method APIs | differential-verified (bounded) | Named v1 reads and regular resource creation |
| Multi-site isolation | implemented (bounded) | Host routing with separate site databases in Gin |
| Desk form metadata | differential-verified (bounded) | Regular DocType bundle |
| Desk sessions | differential-verified (bounded) | Local cookie login, CSRF and logout |
| Desk browser workflow | browser-verified (bounded) | Custom DocType authoring, generated forms, create and reopen |
| Runtime scripting and SDK | missing | JavaScript/Goja selected; implementation and SDK/version/isolation pending |
| Jobs/workflows | missing | M6 |
| Realtime | implemented (bounded) | [Transport and live updates](compatibility/realtime/updates.md) |
| Files/reports/printing/email | missing | M6 |
| Install/migrate/backup/restore | missing | M6 |

The source archive pins framework source. M1-A records image-only linux/amd64
metadata in reference/runtime.lock.json. Native M1-B reads the installed
environment and pinned checkout while keeping sites, processes and data under
Emerald's reference cache. Keep source expectations separate from runtime
differential evidence, explain normalizations and retain meaningful differences.
