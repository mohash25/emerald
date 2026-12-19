# Architecture — D0 proposal

Approved technologies and constraints are in [SPEC.md](../SPEC.md).
The modular Go foundation and explicit site/actor/transaction context are approved. Recommendations below remain proposals unless specifically approved; this approval does not authorize product implementation.

## Proposed structure

Use one Go module with explicit Gin web, Go worker, scheduler, Socket.IO and
script-runner process roles. Keep metadata, document lifecycle, permissions,
sites, schema/patches and app features cohesive. HTTP/client adapters depend on
small application contracts; domain rules do not depend on Gin contexts.
Create packages only when a concrete task needs them. Avoid shared mutable
request/site globals, circular dependencies and empty abstraction layers.

The web layer resolves site, authenticates actor and invokes application behavior.
One application transaction owns a document operation, its child/link writes and
ordered hooks. Goja SDK calls must join that same transaction rather than commit
independently. Queue/email/realtime effects preserve the pinned explicit
commit-timing options; do not invent new defaults.

## Emerald Desk

The browser workspace owns session handling, page navigation and the DocType
sidebar. The form code uses effective metadata to choose controls. The DocType
editor uses the same field type list when defining a new form. The [package
guide](../internal/README.md#desk-frontend) maps each responsibility to its
entry point.

The organization follows the responsibilities in Frappe's `router.js`,
`form/form.js`, `form/layout.js` and `form/controls/control.js`. Emerald uses
its own HTML, CSS and JavaScript modules embedded in the Go binary.

The server authorizes DocType creation on the selected site and publishes the
metadata and PostgreSQL table in one transaction. Both authored and imported
definitions use the same catalog, form metadata API and document operations.

## Site resources and initial capacity

Database-per-site is fixed. Propose a separate PostgreSQL login/database mapping
per site, an allowlisted site resolver and a bounded lazy pool registry. Only the
registry creates pools; site and actor context are explicit in requests and jobs.
Idle expiry and global connection budgets must account for every process role.

Production site count is unspecified. Site count affects pool, worker and runner
budgets, not the framework's features or database-per-site contract. Do not
hard-code a tenant ceiling or claim a production capacity. Use two isolated
sites for correctness; define load/resource targets before capacity acceptance.

## Implementation candidates — not selected

| Area | Recommendation | Evidence / approval gate |
| --- | --- | --- |
| Toolchain | M1-A image metadata pin: Go 1.27.5, linux/amd64 | Image-only metadata in reference/runtime.lock.json; not a completed runtime/oracle lock |
| PostgreSQL | Propose 18.7 for initial evaluation | Pinned Frappe CI uses 18.0; current supported 18-series minor is 18.7. M1 must prove oracle viability |
| Gin | Propose 1.12.0 | User selected Gin; release reviewed, project compatibility untested |
| PostgreSQL driver | pgx v5.11.0 approved for the first M3 read slice | The slice uses pgx with `database/sql`; wider pool ownership has separate scope |
| Redis clients | go-redis 9.22.0 and node-redis 6.4.0 | Approved and tested for realtime Pub/Sub. Cache and job contracts remain separate. |
| Redis service | M1-A image metadata pin: Redis 8.12.2, linux/amd64 | Separate cache/queue policies and compatibility remain unverified |
| Goja | Language/runtime selected; resolve immutable revision before first SDK integration | Do not treat a branch or the latest documentation as a dependency pin |
| Realtime | Node.js sidecar with Socket.IO server and client 4.8.4 | Go publishes committed updates through Redis. Sidecars manage connections and rooms. Go owns session and permission decisions. |
| Jobs | Compare a framework-owned Redis engine with an Asynq adapter | Preserve queue/job behavior; no arbitrary queue library is already compatible |
| Logging/quality | Propose slog, gofmt, vet and targeted tests | Baseline checks are mandatory after Go exists; additional tooling needs review |
| CLI/config | Preserve site JSON config and site/app command contracts | Executable/library and environment mapping remain open |
| Edge/operations | Propose a Compose edge proxy plus persistent site volumes | Proxy, TLS, backup policies and image digests remain open |
| CI | Locally runnable checks before a provider-specific pipeline | No remote or CI provider selected |

These are dated research candidates, not a tested bill of materials. M1-A records versioned image tags, index digests and linux/amd64 child digests in reference/runtime.lock.json. This does not pin application dependency sums, settings, fixtures or startup and does not claim provenance was reverified offline. M1-B/C and remaining dependencies still need explicit approval.

The Frappe oracle needs Python >=3.14,<3.15 and Node >=24; host Python is 3.12.3
and Node is 24.20.0. The native oracle uses the approved installed interpreter,
dependencies and pinned checkout read-only. Its sites, processes and data live
under Emerald's private reference directory. Python and the Frappe installation
are reference/test infrastructure only.

## Tenant-authored Goja scripts

Tenant administrators may author scripts; tenants are mutually untrusted.
The isolation requirements and pending process design are in
[SCRIPTING.md](SCRIPTING.md). No production isolation boundary is proven.

## Templates: compare before choosing

JavaScript/Goja remains the script language regardless of the template decision.

| Option | Frappe template syntax compatibility | Integration cost / limitation |
| --- | --- | --- |
| Gonja/Jinja-style Go engine | Lowest potential syntax conversion | Implement/test Frappe globals, filters, methods, escaping and context; library compatibility claims are not parity evidence |
| Go html/template | Broad syntax/template conversion | Standard-library engine with contextual escaping, but layouts/helpers and behavior need adaptation |
| Scriggo templates | Broad syntax/expression conversion | Inheritance/macros and Go expressions; introduces a distinct template language and does not preserve Jinja automatically |

Emerald ships its own templates. Evaluate Gonja against a pinned test corpus
first. Compare loops, macros, inheritance/includes, missing values, escaping,
dates/currency, locale, authorized document helpers and error locations. No Python helper
execution is permitted. Template-authored capabilities must not expose raw Go
objects, credentials, arbitrary files/network or unscoped database access.

### Evaluation plan — draft, no engine selected

Freeze a framework-only corpus at the approved source pin. Corpus paths below
are relative to `reference/frappe/frappe/`: `www/login.html` and
reachable `templates/web.html`/`templates/base.html`;
`templates/print_formats/standard.html` and
`templates/print_formats/standard_macros.html`;
`templates/print_format/print_format.html`;
`templates/emails/auto_email_report.html`; fixtures from
`tests/test_report_print_format.py`; and scenarios from
`website/doctype/web_template/test_web_template.py`. Include inline Notification
subject/body probes and record reachable dependencies. Compare Gonja,
`html/template` and Scriggo on the same corpus, with fixed clock, locale,
settings and data; capture exact HTML and side effects.

| Check group | Required cases | Decision evidence |
| --- | --- | --- |
| Language/layout | Dynamic extends/includes, app precedence, `super`, `self`, macros/defaults/context, whitespace, loops, mapping/attribute lookup, namespace | Exact output; classify unchanged, adapter, rewrite, approved difference or unsupported; count affected templates/helpers and maintenance cost |
| Values/security | Raw/explicit escape, `safe`, JSON, null/missing/default/nested missing, denied attributes, error locations and Guest error redaction | Frappe uses Jinja `DebugUndefined` and does not explicitly set autoescape; Gonja `StrictUndefined` is not proven equivalent |
| Frappe context | `_`, locale/date/currency/number/RTL/assets, `doc.get_formatted` and child context, hook filters, `json`, `len`, `int`, `str`, `flt`, `global_date_format`, `markdown`, `abs_url`, scoped reads | Record restricted helper observations: pinned `get_all` bypasses permission checks; restricted globals still expose generic read queries and guarded HTTP. Do not adopt these automatically or silently restrict their behavior. A permission-aware scoped SDK is a proposal; behavior differences require an explicit user decision |
| Entry points | Named-path default globals versus inline overrides; `safe_render`, `restrict_globals` and `safe_render_flags` | Treat as distinct controls and prove each against source behavior |
| Tenant boundary | Guest/allowed/denied actors on two sites with same names; concurrent globals, filters, loaders, caches, helpers, nested renders, resource exhaustion/recovery | Reject required behavior or boundary failures without mitigation; defer when evidence is missing; no raw Go objects, credentials, files/network or unscoped SQL |

Allow only narrow, documented normalizations. D0 may explicitly defer engine
selection. Run this evaluation only under a separately approved plan after the
isolated M1 oracle is available. Adoption requires runtime corpus results,
tenant-isolation evidence and explicit user approval. HTML semantics
are evaluated separately from PDF renderer, fonts, assets and pagination. The
contract is source-derived; no oracle or engine tests have run.

All candidates need an explicit isolation policy for untrusted template authors.
Go html/template's security model assumes trusted authors and untrusted data;
contextual escaping alone is not a sandbox for tenant-authored templates.

Template rendering and PDF rendering are separate choices. Preserve HTML output
semantics first; compare renderer output and asset access separately. No engine
or renderer has been selected by this document.

## Sources and evidence

Source-derived template contract paths are relative to
`reference/frappe/frappe/`: `utils/jinja.py`, `utils/safe_exec.py`,
`tests/test_safe_exec.py`, `tests/test_website.py`, `tests/test_printview.py` and
`utils/test_print_format_generator.py`. These are source expectations, not
runtime proof. Repository-level source observations are relative to
`reference/frappe/`: `pyproject.toml`, `package.json` and
`.github/workflows/_base-server-tests.yml`; `config.py` is relative to
`reference/frappe/frappe/`.
Project observations: Go1.25.1, Python3.12.3, Node24.20.0, Docker29.1.3,
Compose5.0.0. These observations are not a runtime lock.

- https://go.dev/dl/?mode=json
- https://www.postgresql.org/support/versioning/
- https://gin-gonic.com/en/blog/releases/release120/
- https://github.com/jackc/pgx/releases/tag/v5.11.0
- https://github.com/redis/go-redis/releases/tag/v9.24.1
- https://github.com/redis/redis/releases/tag/8.12.2
- https://github.com/zishang520/socket.io
- https://github.com/hibiken/asynq
- https://github.com/NikolaLohinski/gonja
- https://pkg.go.dev/html/template
- https://scriggo.com/faq
