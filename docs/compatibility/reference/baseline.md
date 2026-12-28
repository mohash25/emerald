# Reference environments

[Evidence index](../../COMPATIBILITY.md)

## M1-A evidence and limits

Source integrity check passed for 5,777 files. Source observations: pyproject.toml requires Python >=3.14,<3.15; package.json requires Node >=24; Frappe CI references PostgreSQL 18.0; setup action installs redis-server without an exact server version; PostgreSQL support is experimental. The coordinator ran nine black-box tests, offline lock validation, whitespace/link checks and read-only Docker preflight successfully on an isolated candidate; Docker reported linux/amd64 and Compose 5.0.0. Final check and review evidence is supplied with the exact candidate fingerprint in the session. These verify preflight tooling, not framework runtime parity. No images were executed; M1-A does not run Frappe, Emerald or a differential scenario. Oracle/runtime parity remains unverified.

## Native M1-B evidence

Both sites passed the native checks before and after a full reset on Frappe
16.61.0 at `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5`, Python 3.14.10,
PostgreSQL 16.16 and Redis 7.0.15. The checks covered per-site PostgreSQL roles
and cross-site connection denial, HTTP ping and login, document and Redis cache
reads, public file routing, and HTTP 404 for an unknown host. A separate check
confirmed that the reset rotated the PostgreSQL superuser password and both
sites' database and administrator passwords.

Local provenance in `.cache/reference/provenance.json` records installed apps,
Python packages and fixture and settings hashes. These are native reference
observations. Emerald runtime parity still requires differential testing.
