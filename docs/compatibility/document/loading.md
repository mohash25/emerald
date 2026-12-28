# Document and resource reads

[Evidence index](../../COMPATIBILITY.md)

## M3 named document reads

Frappe 16.61.0 at `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` defines the
loading contract in `frappe/model/document.py`. The named-record path selects
the full row and loads each stored child table by parent name, parent DocType
and parent field in ascending `idx` order. The client handlers in
`frappe/desk/form/load.py` and `frappe/api/v1.py` check record access and apply
field-level read restrictions after loading.

Emerald resolves base DocType and DocField rows in the site's database. It
loads named stored documents and applies the caller's read policy, then
filters the parent and child fields using the parent's granted permission
levels. The client boundary omits fields absent from metadata, apart from
standard document properties, and omits masked values conservatively.
Effective metadata customizations, Single and virtual documents, and general
role, share and mask-grant resolution remain outside this slice.

The saved Frappe ToDo resource observations returned 200 for the assignee,
404 with `DoesNotExistError` for an absent name, and 403 with
`PermissionError` for an unrelated user. The two test users had no explicit
roles or shares. The PostgreSQL 16 integration test uses the bounded ToDo
actor rules and maps those HTTP outcomes to reader results and error kinds.
It compares status, priority and the visible keys present in its fixture,
excluding timestamps, trace details and fields absent from the fixture.
The second DocType checks dynamic metadata, complete rows, child table
relationship predicates, field grants, SQL and JSON nulls, and exact numbers.

A live comparison on the isolated native reference site matched 29
`Has Role` children on `User/Administrator`, their parent relationship and
`idx` ordering. The field-filter probe checks that neither implementation
returns role rows without a level-one field grant. Frappe clears the field
and may serialize an empty array. Emerald omits the field in its client
document. This probe isolates the field filter from the record policy.

To repeat the Go integration test, set `EMERALD_M3_TEST_DSN` to a disposable
PostgreSQL database and run `go test -v ./internal/document`. Set
`EMERALD_M3_FRAPPE_OBSERVATIONS` to the saved native observation JSON to replay
the ToDo comparison.

## M3 named resource HTTP read

The pinned Frappe route and envelope come from `frappe/api/v1.py` and
`frappe/api/__init__.py`. The Go HTTP handler returns the filtered document in
`data` on success. It returns an `exc_type` with the error status for the
covered resource errors. The PostgreSQL integration test replayed the saved
native ToDo responses for 200, 404 `DoesNotExistError` and 403
`PermissionError` at the HTTP boundary. The comparison checks fixture fields
and status and exception type while excluding tracebacks and server messages.

Additional Go cases cover a restricted field, a mismatched site, a guest
actor, an encoded slash, a trailing slash and an unsupported method option.
The test uses injected request scope. Gin composition, production
authentication and site routing, method dispatch and link expansion have
separate scope.
