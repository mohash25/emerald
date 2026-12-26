# Emerald

Emerald is a Go/Gin and PostgreSQL framework based on Frappe's DocType and
document architecture. Emerald implements the backend and Desk independently.
Frappe is used only as a source and test reference. The approved scope and
stack are in [SPEC.md](SPEC.md).

Find the entry points for reading, listing and creating documents in
[Emerald internals](internal/README.md#document-operations).

Current phase is M3. The Go prototype includes named document reads, Gin site
routing, and regular DocType schema sync. Runtime scripting uses JavaScript
through Goja, with SDK and execution design tracked in [SCRIPTING](docs/SCRIPTING.md).

Read [STATUS](docs/STATUS.md) for handoff, [PLAN](docs/PLAN.md) for draft
milestones, [ARCHITECTURE](docs/ARCHITECTURE.md) for internal proposals,
[FRAPPE_CONVENTIONS](docs/FRAPPE_CONVENTIONS.md) and
[SOURCE_MAP](docs/SOURCE_MAP.md) for source notes, and
[AGENT_WORKFLOW](docs/AGENT_WORKFLOW.md) for task/commit controls.
The user authorized one complete bootstrap cleanup/setup candidate as a
coherent first commit, conditional on checks and review. The coordinator stages
and commits it; future commits require separate explicit approval.

The original bench remains untouched. Source artifacts are local; see
[reference README](reference/README.md) for preservation instructions.

## Run the local DocType demo

From the repository root, point the demo at a fresh PostgreSQL database. The
server imports the [Demo Task](internal/schema/testdata/apps/demo/demo/tasks/doctype/demo_task/demo_task.json)
and [Demo Note](internal/schema/testdata/apps/demo/demo/tasks/doctype/demo_note/demo_note.json)
definitions on startup. Emerald creates their metadata and tables.

```sh
createdb emerald_demo
export EMERALD_DEMO_DSN='postgres:///emerald_demo?host=/var/run/postgresql'
export EMERALD_DEMO_TOKEN="$(openssl rand -hex 24)"
go build -o /tmp/emerald-demo ./cmd/emerald-demo
/tmp/emerald-demo &
demo_pid=$!
```

Open [Emerald Desk](http://127.0.0.1:8080/desk) and sign in as
`demo@example.test` with the value of `EMERALD_DEMO_TOKEN`. Choose Demo Task
or Demo Note, fill out the generated form, and select **Create record**. The
result opens at a record URL you can reload or bookmark. You can also open an
existing record by its ID.

To define your own DocType, select **New DocType** in the sidebar. Enter a name,
add fields and choose their types, then select **Create DocType**. Desk opens
the generated form immediately. Create a record there and use its URL to reopen
it. Custom DocTypes and records stay in the demo database across restarts.

To try stored permissions, also set a separate `EMERALD_DEMO_READER_TOKEN`
before starting the demo. As `demo@example.test`, create a Demo Task and
keep its URL. In **Role Permissions**, choose `purchaser@example.test`,
a role such as `Purchasing User`, and **Demo Task**. Load the settings,
assign the role, enable **Read records and lists**, and save. In a private
window, sign in as `purchaser@example.test` with the reader token and open
the saved URL. Clear Read and Select as the administrator, then reload
the reader's tab to verify revocation.

Set `EMERALD_CACHE_REDIS_URL` to enable the Redis permission cache, for
example `redis://127.0.0.1:6379/0`. The demo configures this connection
independently of realtime. Permission checks read PostgreSQL whenever
the cache is unavailable.

Use your own PostgreSQL DSN if you connect over TCP. To try the same workflow
through the API, create a record in the same shell once the server starts.

```sh
curl -fsS http://127.0.0.1:8080/api/resource/Demo%20Task \
  -H "Authorization: Bearer $EMERALD_DEMO_TOKEN" \
  -H 'Content-Type: application/json' \
  --data '{"title":"My first generated document","estimate":12.5,"completed":1}'
```

Copy the returned `data.name` into `name` and read the document.

```sh
name='PASTE_DATA_NAME_HERE'
curl -fsS "http://127.0.0.1:8080/api/resource/Demo%20Task/$name" \
  -H "Authorization: Bearer $EMERALD_DEMO_TOKEN"
```

Create a Demo Note through the same endpoint. The definition supplies the
different fields and the default state, `Draft`.

```sh
curl -fsS http://127.0.0.1:8080/api/resource/Demo%20Note \
  -H "Authorization: Bearer $EMERALD_DEMO_TOKEN" \
  -H 'Content-Type: application/json' \
  --data '{"subject":"A second DocType","publish_on":"2026-01-02"}'
```

The server binds to loopback and uses the demo token for both requests.
You can restart it against the same database to verify that schema sync
preserves the record.

Fetch the Demo Task form metadata through Emerald's compatibility API.

```sh
curl -fsS 'http://127.0.0.1:8080/api/method/frappe.desk.form.load.getdoctype?doctype=Demo%20Task&with_parent=1' \
  -H "Authorization: Bearer $EMERALD_DEMO_TOKEN"
```

### Try the cookie session

While the demo is running, sign in as the demo user. Use the demo token
as the password. The session lives in the site's PostgreSQL database. The
same cookie works after restarting the demo against that database until the
session expires or you log out.

```sh
login_state=$(mktemp -d)
curl -fsS http://127.0.0.1:8080/api/method/login \
  -c "$login_state/cookies" -D "$login_state/headers" \
  --data-urlencode 'usr=demo@example.test' \
  --data-urlencode "pwd=$EMERALD_DEMO_TOKEN"
csrf=$(awk 'tolower($1) == "x-frappe-csrf-token:" { sub(/\r$/, "", $2); print $2 }' "$login_state/headers")

curl -fsS 'http://127.0.0.1:8080/api/method/frappe.desk.form.load.getdoctype?doctype=Demo%20Note&with_parent=1' \
  -b "$login_state/cookies"

curl -fsS http://127.0.0.1:8080/api/resource/Demo%20Note \
  -b "$login_state/cookies" -H "X-Frappe-CSRF-Token: $csrf" \
  -H 'Content-Type: application/json' --data '{"subject":"Created with a session"}'

curl -fsS http://127.0.0.1:8080/api/method/logout \
  -b "$login_state/cookies" -c "$login_state/cookies" \
  -H "X-Frappe-CSRF-Token: $csrf" --data ''
kill "$demo_pid"
```
