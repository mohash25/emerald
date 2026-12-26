# Emerald internals

## Document operations

| If you want to… | Start here |
| --- | --- |
| Open an existing record | [Reader.Read](document/reader.go). Loads the document and applies record and field permissions. |
| List records in Desk | [Reader.List](document/list.go). Checks list access, selects visible fields and fetches one page. |
| Save changes to an existing record | [Reader.Update](document/update.go). Locks the draft, checks write access and rejects stale edits. |
| Delete a draft record | [Reader.Delete](document/delete.go). Checks delete access before removing the locked row. |
| Save a new record | [Creator.Create](document/create.go). Checks create access, validates fields and inserts the record. |
| Load a complete document in trusted server code | [Reader.GetDoc](document/reader.go). Loads the document and its child tables. |
| See how read access becomes visible fields | [read_permissions.go](document/read_permissions.go). Applies the policy decision to the loaded document. |
| Build a form for a DocType | [FormReader.ReadBundle](metadata/form_reader.go). Reads the field definitions that Desk renders. |
| Save a new DocType from Desk | [DocTypeAuthor.Create](schema/doctype.go). Publishes the definition and creates its table in one transaction. |

The HTTP handlers in [api](api) call these entry points. For any request
the [web server](web/server.go) selects the site from the hostname and
authenticates the actor before handing the request to the API. Document,
metadata, schema, permission and session operations use the database
they were bound to at setup. Policy callbacks that accept the operation's
transaction receive its site from the service that opened it.

## Supporting packages

| Domain | Behavior | Start here |
| --- | --- | --- |
| Metadata | Read and write raw DocType JSON | [metadata/doctype_json.go](metadata/doctype_json.go) |
| Metadata | Read site DocType and DocField rows | [metadata/doctype_from_db.go](metadata/doctype_from_db.go) |
| API | Serve Desk DocType metadata and document info | [api/form_load.go](api/form_load.go) |
| API | Read one named resource over HTTP | [api/resource_read.go](api/resource_read.go) |
| API | List resources over HTTP | [api/resource_list.go](api/resource_list.go) |
| API | Update an existing resource over HTTP | [api/resource_update.go](api/resource_update.go) |
| API | Create a resource over HTTP | [api/resource_create.go](api/resource_create.go) |
| Schema | Import DocType JSON and synchronize its PostgreSQL table | [schema/sync.go](schema/sync.go) |
| Schema | Install permission DocTypes during site setup | [schema/permissions.go](schema/permissions.go) · [Core definitions](core/doctype) |
| Permission | Authorize record operations and resolve the actor's effective role grants | [permission/permissions.go](permission/permissions.go) |
| Permission | Grant or revoke role membership and DocType access | [permission/permission_manager.go](permission/permission_manager.go) |
| Permission | Manage and apply User Permissions for records and Links | [permission/user_permission.go](permission/user_permission.go) |
| Cache | Reuse site-scoped Redis hashes and verify the permission input revisions | [cache/redis_wrapper.go](cache/redis_wrapper.go) · [permission/cache.go](permission/cache.go) |
| Permission | Grant, revoke and enforce individual document shares | [permission/share.go](permission/share.go) |
| Session | Persist, rotate and expire browser sessions in site PostgreSQL | [session/sessions.go](session/sessions.go) |
| Web | Compose Gin, configured sites and authentication | [web/server.go](web/server.go) |
| Database | Decode PostgreSQL rows and quote identifiers | [database/postgres](database/postgres) |

The document package follows Frappe's `model/document.py` for loading and
`desk/form/load.py` for client reads. It uses metadata to discover fields and
child tables. The PostgreSQL package handles database values and identifiers.

The file names follow the upstream behavior owners where they help locate
the corresponding code. `api/form_load.go` holds the methods from
`desk/form/load.py`. The DocType controller's authoring responsibilities
are in `schema/doctype.go`, while model sync is in `schema/sync.go`.
Session persistence is in `session/sessions.go`, corresponding to
`frappe/sessions.py`. The Go packages retain Emerald's approved PostgreSQL
and HTTP boundaries.

## Desk frontend

Desk serves Emerald's browser modules from [desk/web](desk/web).

| Behavior | Start here |
| --- | --- |
| Start Desk and select the active view | [desk.js](desk/web/desk.js) |
| Talk to the Go APIs and attach the session token | [api.js](desk/web/api.js) |
| Manage navigation, account and page feedback | [workspace](desk/web/workspace) |
| Render a DocType form and create or open records | [form](desk/web/form) |
| List and open records from a DocType | [list/records.js](desk/web/list/records.js) |
| Define a new DocType and open its generated form | [doctype/editor.js](desk/web/doctype/editor.js) |
| Manage role assignments and DocType grants | [permissions/permission_manager.js](desk/web/permissions/permission_manager.js) |
| Manage restrictions on the records a user can select | [permissions/user_permission_manager.js](desk/web/permissions/user_permission_manager.js) |
| Share a record for reading or revoke a share | [form/share.js](desk/web/form/share.js) |
| Serve the embedded shell and modules | [assets.go](desk/assets.go) |
