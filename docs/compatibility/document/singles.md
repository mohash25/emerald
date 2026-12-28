# System Settings Single and authentication policies

[Evidence index](../../COMPATIBILITY.md)

**Source and native observations.** Frappe 16.61.0 at
`8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` defines System Settings in
`frappe/core/doctype/system_settings/system_settings.json` with
`issingle=1` and System Manager read, write, create and share rights.
`database/postgres/framework_postgres.sql` installs tabSingles with
doctype, field and text value plus an index on (doctype, field).
PostgreSQL updatedb skips Single tables. Installer.init_singles skips
populated Singles and saves new defaults without mandatory validation.

`model/document.py` load_from_db uses Database.get_singles_dict with
optional row locking, falls back to new_doc and fixes numeric types.
update_single replaces that DocType's rows. The v1 read and update
handlers check permissions separately and filter returned fields.
`desk/form/load.py` checks read access. The JS model uses the DocType
as the default name and form.js treats Singles as having no list.

SystemSettings.validate checks expiry and score. on_update clears
settings caches. get_system_settings uses request-local state backed by
client_cache.get_doc. User password checks and sessions.get_expiry_period
use that accessor. In contrast, auth.get_login_attempt_tracker calls
get_doc directly. Session cache expiry reads the stored session duration,
while the database fallback uses the current settings threshold.

The isolated HTTP probe used GET and PUT on
`/api/resource/System%20Settings/System%20Settings`. Administrator GET
and a GET with the final segment replaced by other both returned 200
with canonical name System Settings. Guest received 403 PermissionError.
Neither a regular System Settings table nor typed SQL columns existed.

| Field | Initial GET | Updated GET |
| --- | --- | --- |
| session_expiry | `"170:00"` | `"01:30"` |
| enable_password_policy | 1 | 1 |
| minimum_password_score | `"2"` | `"4"` |
| allow_consecutive_login_attempts | 10 | 1 |
| allow_login_after_fail | 60 | 3 |

All five were text in tabSingles. On the unconfigured fixture a valid
authentication-only PUT failed with 417 MandatoryError. Language and
time zone were unset. Supplying en and UTC allowed the save. Zero
expiry, missing enabled score and score 5 gave 417 ValidationError
with those prerequisites supplied. The save response retained cookie
Max-Age 612000. The next GET and a fresh login used 5400. Site B
retained the original settings and 612000.

Two failed logins from the same test address returned 401, then the
third returned 500 SecurityException. After the three-second window
another failure returned 401. Disabling password policy cleared the
score to an empty string. With threshold zero four failures returned
401. The probe restored site A's original System Settings rows and
verified the five original values. Local captures reside under
`.cache/reference/settings-probe/` in fresh.json and observations.json.
The Emerald comparison below covers storage and reads only.

**OpenCode coordinator source trace.** The pinned owners for the first
slice are:

- Definition and validation: `frappe/core/doctype/doctype/doctype.json`
  and `doctype.py`. `set_defaults_for_single_and_table` clears
  `allow_import`, `allow_rename`, `is_submittable` and `istable` for a
  Single; `check_unique_and_text` clears `unique` and `search_index`.
  `model/naming.py` (`set_new_name`) fixes a Single's name to its
  DocType.
- Install and sync: `model/sync.py` and `modules/import_file.py` import
  definitions. `DocType.on_update` calls `db.updatedb`, and
  `database/postgres/database.py` (`updatedb`) skips DDL when
  `issingle`. `installer.py` (`post_install`, `init_singles`)
  initializes only Singles with no `tabSingles` rows using `new_doc`
  with mandatory and validation checks ignored.
  `database/postgres/framework_postgres.sql` owns the shared
  `tabSingles` table and its `(doctype, field)` index.
- Loading and defaults: `database/database.py` (`get_singles_dict`,
  `get_values_from_single`) selects `(field, value)` rows by `doctype`
  with optional `FOR UPDATE`. `model/document.py` (`load_from_db`)
  uses that map, falls back to `new_doc` when no rows exist, and then
  applies `init_from_dict`, `init_valid_columns` and
  `_fix_numeric_types`. `model/create_new.py` (`get_new_doc`,
  `make_new_doc`, `get_static_default_value`) applies metadata defaults,
  including `__user`, `Today` and the first Select option, while
  skipping the title field's static default. `model/meta.py` and
  `model/__init__.py` distinguish value fields from layout and
  no-value fields. `model/document.py` (`update_single`) replaces the
  DocType's rows with the valid-field map, including `name` when it is
  present.
- Client read path: `permissions.py` (`has_permission`) resolves a
  Single under its canonical DocType name and disables strict User
  Permission checking for Singles. `api/v1.py` (`read_doc`) and
  `desk/form/load.py` (`getdoc`) check read access and field levels.

Emerald's owners remain `internal/schema` for definition storage and
`tabSingles` initialization, `internal/document/load_from_db.go` and
`load_locked.go` for the loader branches, and the existing permission
engine and field filter for exposed reads. No settings-specific
repository is needed.

**Single load comparison.** A second native probe used get_doc with
for_update and the requested name alias. The installed document had a
stored name of System Settings and a text idx of "0". Deleting all
settings rows inside the test transaction yielded default values and
the canonical name. Inserting only session_expiry produced the requested
name, missing Check as zero and missing Int and Select as null. A stored
Check of "2" loaded as 2. Rollback restored the original values.
A separate in-process metadata probe showed that stored JSON, Long Int
and Duration remained text and a Check containing "true" loaded as 0.
Local captures are `.cache/reference/settings-probe/single.json` and
`types.json`. These probes exercised the loader, without installing
additional DocTypes on the reference sites.

**Emerald implementation and checks.** OpenCode supplied the initial
Go implementation. Trusted schema sync accepts scalar Singles, skips
per-type DDL, rejects unsupported storage changes and initializes
tabSingles only when the type has no rows. The loader handles locked
reads, stored text and numeric conversion, and new-document fallback.
Exposed reads retain record and field filtering. List, create, update
and delete remain unavailable for Singles in this slice.

The local two-site replay synced the pinned System Settings JSON and
compared name, owner, docstatus, idx and the five authentication fields
against native installed, empty, partial and numeric Check observations.
The same DocType retained distinct values across sites. A competing
UPDATE timed out while the read transaction held row locks. Local runner
and captures are under `.cache/single-review/`. The schema fixture
separately covers repeat sync, two Singles, protected fields, denied
access, unsupported operations and ordinary document regressions. These
checks do not cover policy consumers or UI administration.
