# Internal Go packages

| Domain | Behavior | Start here |
| --- | --- | --- |
| Document | Site-bound `GetDoc` and `Read` entry points | [document/reader.go](document/reader.go) |
| Document | Create a document from site metadata | [document/create.go](document/create.go) |
| Document | Load the parent row and hydrate child tables | [document/load_from_db.go](document/load_from_db.go) |
| Document | Check record access and filter parent and child fields | [document/read_permissions.go](document/read_permissions.go) |
| Metadata | Read and write raw DocType JSON | [metadata/doctype_json.go](metadata/doctype_json.go) |
| Metadata | Read site DocType and DocField rows | [metadata/doctype_from_db.go](metadata/doctype_from_db.go) |
| Metadata | Build a Desk form bundle | [metadata/form_reader.go](metadata/form_reader.go) |
| API | Serve the Desk metadata method | [api/form_metadata.go](api/form_metadata.go) |
| API | Read one named resource over HTTP | [api/resource_read.go](api/resource_read.go) |
| API | Create a resource over HTTP | [api/resource_create.go](api/resource_create.go) |
| Schema | Import DocType JSON and synchronize its PostgreSQL table | [schema/sync.go](schema/sync.go) |
| Schema | Author a custom DocType on a site | [schema/author.go](schema/author.go) |
| Session | Persist, rotate and expire browser sessions in site PostgreSQL | [session/store.go](session/store.go) |
| Web | Compose Gin, configured sites and authentication | [web/server.go](web/server.go) |
| Database | Decode PostgreSQL rows and quote identifiers | [database/postgres](database/postgres) |

The document package follows Frappe's `model/document.py` for loading and
`desk/form/load.py` for client reads. It uses metadata to discover fields and
child tables. The PostgreSQL package handles database values and identifiers.

## Desk frontend

Desk serves Emerald's browser modules from [desk/web](desk/web).

| Behavior | Start here |
| --- | --- |
| Start Desk and select the active view | [desk.js](desk/web/desk.js) |
| Talk to the Go APIs and attach the session token | [api.js](desk/web/api.js) |
| Manage navigation, account and page feedback | [workspace](desk/web/workspace) |
| Render a DocType form and create or open records | [form](desk/web/form) |
| Define a new DocType and open its generated form | [doctype/editor.js](desk/web/doctype/editor.js) |
| Serve the embedded shell and modules | [assets.go](desk/assets.go) |
