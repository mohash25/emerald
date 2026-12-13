# Frappe conventions — pinned-source review

Target commit: 8b19f8c8e334b48e14ecee7231a1a98774c2ebd5.
This document is source-reviewed behavior, not runtime verification.

## Migration contract

Source: reference/frappe/frappe/migrate.py and
reference/frappe/frappe/modules/patch_handler.py.

The inspected migration path registers new modules and runs before_migrate hooks;
runs pre_model_sync patches; synchronizes models; runs post_model_sync patches;
synchronizes jobs, fixtures and other framework data/customizations; records
installed application versions; runs after_migrate hooks; and performs teardown,
cache/search/realtime work. Preserve phase order and study failure/transaction
behavior rather than wrapping the entire command in an invented single transaction.

patches.txt supports legacy entries and pre_model_sync/post_model_sync sections,
dotted patch identifiers, patch history and failure/skipping rules. The pinned
handler also supports execute: and finally: forms and never_skip_patches hooks.
Python compatibility is excluded. Map patch handlers to the selected runtime
SDK explicitly; do not execute or pretend to support arbitrary Python
execute: statements. Preserve ordering/history with a reviewed new dispatcher.

Do not substitute numbered generic SQL migrations for this app contract.
DocType JSON synchronization is part of migration, not optional manual SQL.
Internal framework bootstrap must be designed without a conflicting public
convention; present any bootstrap tooling separately for review.

## Paths and artifacts

Preserve the Frappe-compatible external layout and identifiers:

```text
apps/<app>/<app>/modules.txt
apps/<app>/<app>/patches.txt
apps/<app>/<app>/patches/...
apps/<app>/<app>/<module>/doctype/<doctype>/<doctype>.json
apps/<app>/<app>/<module>/doctype/<doctype>/<doctype>.js
apps/<app>/<app>/<module>/report/...
apps/<app>/<app>/public/...
apps/<app>/<app>/templates/...
apps/<app>/<app>/www/...
sites/apps.txt
sites/common_site_config.json
sites/<site>/site_config.json
sites/<site>/public/files/
sites/<site>/private/files/
sites/<site>/private/backups/
sites/<site>/locks/
sites/<site>/logs/
```

Python controller execution and Python import semantics are excluded. Preserve
external app/site paths and dotted logical identifiers. The JavaScript/Goja
script files, handler registry and mapping from those identifiers to handlers
remain pending design. This tree does not authorize a particular hooks.go
layout or moving app artifacts into an unrelated internal/ hierarchy. Keep
public app conventions separate from Go's internal framework package design.

Config evidence: frappe/config.py merges common/site settings and handles
supported environment overrides. Reproduce actual precedence after detailed
tests; do not replace site_config.json with an unrelated YAML convention.
Site directories: frappe/installer.py make_site_dirs.
Databases: frappe/database/postgres/setup_db.py provisions a site's PostgreSQL DB
and privileges; use database-per-site as selected by the user.

## Jobs and scheduling

Source: frappe/utils/background_jobs.py, frappe/utils/scheduler.py and
frappe/core/doctype/scheduled_job_type/.

The pinned job code uses RQ and Redis. The inspected defaults include short,
default and long queues, ordered queue handling, site-prefixed job identifiers,
enqueue_after_commit, deduplication, callbacks, timeouts and failure/result state.
Inventory actual retry/priority/cancellation behavior from source and tests.

The user chose Redis-backed Go workers with observable parity. Existing RQ
workers need not consume Emerald jobs. The Go queue representation can differ
internally, but external worker/job status, API and framework behavior must be
covered by compatibility tests. Do not adopt River or assume a generic Redis
library provides parity automatically.

Frappe's scheduler is not simply RQ's periodic scheduler: the inspected worker
disables the RQ scheduler. The Frappe scheduler uses a configurable tick,
a process file lock, per-site state and Scheduled Job Type documents to enqueue
work through Redis. Preserve those contracts; Redis selection does not imply
that all schedule metadata or leader state lives in Redis.

## Desk, realtime and files

Use the pinned browser client in the isolated oracle to observe routes, method
contracts and workflow outcomes. Emerald Desk implements those contracts with
its own UI and assets. The pinned Socket.IO client is a compatibility test input.
`frappe/realtime/README.md` describes the reference's Python realtime process.
The implementation of Emerald's approved Socket.IO contract is still unselected.

Local files retain public/private paths and access checks. Private file content
must not become public merely because it sits on a shared Compose volume.

## Other feature families needing detailed inventory

Search includes full_text_search.py, website_search.py and sqlite_search.py in
frappe/search/. Do not assume PostgreSQL full-text search alone matches them.
Templates use Jinja adapters/globals. Printing contains multiple rendering paths;
selecting one generic PDF library does not establish their parity. Email includes
outbound and inbound behavior. Reports include code execution and permissions.

Tests must enumerate pinned framework features, including those not named here.
This review is an entry point, not a complete compatibility specification.
