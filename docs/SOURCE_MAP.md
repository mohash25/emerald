# Pinned source entry points

Paths are relative to reference/frappe/ at the locked commit.
Navigation aids only; inspect imports and upstream tests before implementation.

| Concern | Entry points |
| --- | --- |
| DocType | frappe/core/doctype/doctype/doctype.json; doctype.py |
| DocField | frappe/core/doctype/docfield/docfield.json |
| Metadata | frappe/model/meta.py; frappe/model/__init__.py |
| Documents | frappe/model/base_document.py; frappe/model/document.py |
| Naming | frappe/model/naming.py |
| Queries | frappe/model/db_query.py |
| Permissions | frappe/permissions.py |
| Cache | frappe/utils/redis_wrapper.py; frappe/cache_manager.py |
| Requests | frappe/app.py; frappe/auth.py; frappe/handler.py |
| User lifecycle | frappe/core/doctype/user/user.json; user.py; frappe/core/doctype/has_role/has_role.json |
| Credential storage and sessions | frappe/installer.py; frappe/database/postgres/database.py; frappe/utils/password.py; frappe/auth.py; frappe/sessions.py |
| Password policy and login attempts | frappe/utils/password_strength.py; frappe/core/doctype/user/user.py; frappe/auth.py; frappe/core/doctype/system_settings/system_settings.json |
| APIs | frappe/api/__init__.py; frappe/api/v1.py; frappe/api/v2.py |
| Database/schema | frappe/database/; frappe/database/postgres/database.py; frappe/database/postgres/schema.py |
| Sync/migrations | frappe/model/sync.py; frappe/migrate.py |
| Single DocTypes | frappe/database/postgres/framework_postgres.sql; frappe/database/postgres/database.py; frappe/database/database.py; frappe/model/document.py; frappe/model/create_new.py; frappe/model/meta.py; frappe/installer.py; frappe/core/doctype/doctype/doctype.py |
| System Settings administration | frappe/core/doctype/system_settings/{system_settings.json,system_settings.py,system_settings.js}, frappe/core/doctype/language/{language.json,language.py}, frappe/geo/languages.csv, frappe/utils/momentjs.py, frappe/desk/search.py, frappe/desk/form/{load,save}.py, frappe/desk/page/setup_wizard/setup_wizard.py |
| Jobs/realtime | frappe/utils/background_jobs.py; frappe/realtime/; realtime/ |
| Desk | frappe/boot.py; frappe/public/js/frappe/; frappe/desk/ |
| Starter reading fixtures | frappe/desk/doctype/todo/todo.json; frappe/core/doctype/docfield/docfield.json |
| Test entry points | frappe/tests/test_api.py; frappe/tests/test_api_v2.py; frappe/core/doctype/doctype/test_doctype.py |
| Extensions/scripts | frappe/hooks.py; frappe/utils/safe_exec.py; frappe/core/doctype/server_script/server_script.py |
| Migration conventions | frappe/migrate.py; frappe/modules/patch_handler.py |
| Scheduler | frappe/utils/scheduler.py; frappe/core/doctype/scheduled_job_type/ |
| Config/files | frappe/config.py; frappe/installer.py; frappe/utils/file_manager.py |

Add task-specific behavior notes with functions, edge cases, and tests.

## Implemented Emerald entry points

| Frappe owner | Emerald owner | What to trace |
| --- | --- | --- |
| `frappe/app.py`, `frappe/auth.py` | `internal/web/server.go`, demo auth adapter | Select the site and authenticate before dispatch. |
| `frappe/auth.py`, `frappe/utils/password.py`, `frappe/installer.py` | `internal/auth/auth.go`, `internal/auth/password.go`, `internal/schema/site_users.go` | Resolve User credentials and lock the User while issuing a site session. Create reserved users and keep credential hashes in `__Auth`. |
| `frappe/utils/password_strength.py`, `frappe/auth.py` | `internal/auth/password_strength.go`, `internal/auth/login_attempts.go` | Check initial password strength and maintain login attempt counters. The Redis wrapper binds hash names to the site's database. |
| `frappe/core/doctype/user/user.py`, `frappe/model/document.py` | `internal/core/doctype/user/user.go`, `internal/document/controller.go` | Validate Core User documents through regular saves. Commit session revocation with disable and publish permission revisions with User writes. |
| `frappe/sessions.py`, `frappe/database/postgres/framework_postgres.sql` | `internal/session/sessions.go` | Store hashed session IDs, resolve active sessions, refresh idle time, and publish committed changes to the site’s Redis session hash. |
| `frappe/auth.py` CookieManager, `frappe/app.py` sync_database | `cmd/emerald-demo/browser_session.go` | Renew sid before writing response headers and perform the conditional session update after successful dispatch. |
| `frappe/model/document.py`, `frappe/model/naming.py` | `internal/document/load_from_db.go`, `internal/document/naming.go`, `internal/document/notify_update.go` | Hydrate metadata-driven records, allocate names and notify after a successful write. |
| `frappe/model/db_query.py`, `frappe/desk/search.py` | `internal/document/list.go`, `internal/document/links.go` | Apply access and field rules before paginating. |
| `frappe/core/doctype/doctype/doctype.py`, `frappe/model/sync.py` | `internal/schema/doctype.go`, `internal/schema/sync.go` | Validate DocType definitions and synchronize PostgreSQL storage. |
| `frappe/permissions.py`, `frappe/share.py`, Core permission DocTypes | `internal/permission/permissions.go`, `internal/permission/share.go`, `internal/core/doctype/` | Resolve role rules, linked-record restrictions and named grants. |
| `frappe/utils/redis_wrapper.py`, `frappe/cache_manager.py`, User and User Permission controllers | `internal/cache/redis_wrapper.go`, `internal/permission/cache.go`, `permission_manager.go`, `user_permission.go` | Use request-local and site Redis hashes. Role and User Permission writes update PostgreSQL revisions, then evict the actor's stale cache entries after commit. |
| `frappe/desk/form/load.py`, Desk ListView | `internal/api/form_load.go`, `internal/desk/web/list/records.js` | Serve form metadata and document info, and apply the configured list order. |
| `frappe/realtime/`, `realtime/index.js` | `internal/realtime/bridge.go`, `realtime/server.cjs` | Route committed events through Redis to the Socket.IO sidecar. |

The public app and site layout is tracked in
[Frappe conventions](FRAPPE_CONVENTIONS.md). See
[Compatibility evidence](compatibility/reference/audit.md#cross-domain-parity-audit) for
runtime checks and the limits of this audit.
