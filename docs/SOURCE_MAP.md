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
| Requests | frappe/app.py; frappe/auth.py; frappe/handler.py |
| APIs | frappe/api/__init__.py; frappe/api/v1.py; frappe/api/v2.py |
| Database/schema | frappe/database/; frappe/database/postgres/database.py; frappe/database/postgres/schema.py |
| Sync/migrations | frappe/model/sync.py; frappe/migrate.py |
| Jobs/realtime | frappe/utils/background_jobs.py; frappe/realtime/; realtime/ |
| Desk | frappe/boot.py; frappe/public/js/frappe/; frappe/desk/ |
| Starter reading fixtures | frappe/desk/doctype/todo/todo.json; frappe/core/doctype/docfield/docfield.json |
| Test entry points | frappe/tests/test_api.py; frappe/tests/test_api_v2.py; frappe/core/doctype/doctype/test_doctype.py |
| Extensions/scripts | frappe/hooks.py; frappe/utils/safe_exec.py; frappe/core/doctype/server_script/server_script.py |
| Migration conventions | frappe/migrate.py; frappe/modules/patch_handler.py |
| Scheduler | frappe/utils/scheduler.py; frappe/core/doctype/scheduled_job_type/ |
| Config/files | frappe/config.py; frappe/installer.py; frappe/utils/file_manager.py |

Add task-specific behavior notes with functions, edge cases, and tests.
