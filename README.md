# Emerald

Emerald is a Go/Gin and PostgreSQL framework based on Frappe's DocType and
document architecture. Emerald implements the backend and Desk independently.
Frappe is used only as a source and test reference. The approved scope and
stack are in [SPEC.md](SPEC.md).

Find the entry points for reading, listing and creating documents in
[Emerald internals](internal/README.md#document-operations).

## Continue development

Open Codex at the repository root and start with [AGENTS.md](AGENTS.md)
and [STATUS](docs/STATUS.md). They carry the project rules, current
milestone, and handoff across sessions and clones. Use
[PLAN](docs/PLAN.md) for approved and proposed slices,
[SOURCE_MAP](docs/SOURCE_MAP.md) to locate the pinned Frappe behavior
owner, and [COMPATIBILITY](docs/COMPATIBILITY.md) for existing evidence.
[AGENT_WORKFLOW](docs/AGENT_WORKFLOW.md) describes candidate verification
and the required approval before each commit.

From a fresh clone with Go 1.25 and Python 3, run the baseline checks:

```sh
go test ./...
go vet ./...
go -C tools/refcheck test ./...
python3 -m unittest discover -s tools -p 'test_*.py'
```

PostgreSQL, Redis, Socket.IO, and the native Frappe oracle are used by
specific integration checks. Tests that depend on disposable services
and oracle captures skip until their fixture environment is supplied.
Use the [local demo](#run-the-local-doctype-demo) and
[realtime setup](realtime/README.md) for development. Restore the pinned
reference and configure the isolated native oracle using the
[reference setup](reference/README.md). Reference source, local runtime
data, credentials, and oracle captures live outside Git.

See [third-party notices](THIRD_PARTY_NOTICES.md) for the bundled
Frappe-derived DocType definitions.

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
`Administrator` with the value of `EMERALD_DEMO_TOKEN`. Emerald uses
that value to set the initial password on a fresh site. Use the stored
password on later restarts.
Choose Demo Task
or Demo Note, fill out the generated form, and select **Create record**. The
result opens at a record URL you can reload or bookmark. You can also open an
existing record by its ID.

To define your own DocType, select **New DocType** in the sidebar. Enter a name,
add fields and choose their types, then select **Create DocType**. Desk opens
the generated form immediately. Create a record there and use its URL to reopen
it. Custom DocTypes and records stay in the demo database across restarts.

To try managed users, first create a Demo Task and keep its URL. In
**Role Permissions**, select `Administrator`, enter a role such as
`Task Reader`, and choose **Demo Task**. Enable **Read records and lists**
and save the rule. In **User**, create a record with an email, first
name, initial password, and the `Task Reader` role. Open the saved task
in a private browser window and sign in with the new user's email and
password. Edit the User from the administrator window and clear
**Enabled**. The private window's existing session loses access.

Set `EMERALD_CACHE_REDIS_URL` to enable the Redis permission cache and
managed-login attempt tracking, for example `redis://127.0.0.1:6379/0`.
The demo configures this connection independently of realtime.
Permission checks fall back to PostgreSQL when the cache is unavailable.

Use your own PostgreSQL DSN if you connect over TCP. The following bearer
examples use the earlier two-account fixture mode. Set a separate
`EMERALD_DEMO_READER_TOKEN` before starting the demo to run that mode.
For managed users, use the [cookie session example](#try-the-cookie-session).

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

### Edit System Settings

On a fresh managed site, sign in as Administrator or a System Manager.
Open [System Settings](http://127.0.0.1:8080/desk?doctype=System+Settings)
and choose **Edit record**. Select a language and time zone, set Session
Expiry to `02:15`, then save and reopen the form. The time zone becomes
read-only after the first save.

With Redis tracking enabled, **Allow Consecutive Login Attempts** sets
the site limit. **Allow Login After Fail** sets the window in seconds
from the first failure (default 60). At a limit of 1, two failures block
the third attempt until that window expires. A nonpositive limit or
delay disables blocking. Changing either setting resets the site's
counters. Password checks and session expiry still use defaults.

### Try the cookie session

While the managed-user demo is running, sign in as Administrator. Use
the configured initial password on a fresh site. Managed sessions have a
170-hour idle timeout. A successful authenticated browser request renews
the sid cookie. The server updates the session after ten minutes of
elapsed time or when the configured Redis cache misses. The same cookie
works across restarts against the same PostgreSQL database until expiry,
logout, rotation or User revocation. PostgreSQL verifies every resume,
including Redis hits.

```sh
login_state=$(mktemp -d)
curl -fsS http://127.0.0.1:8080/api/method/login \
  -c "$login_state/cookies" -D "$login_state/headers" \
  --data-urlencode 'usr=Administrator' \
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
