# Framework source pin

frappe.lock.json pins Frappe Framework v16.61.0 by commit, tree and the SHA-256
of its captured git archive. Only the framework is in scope; no ERPNext or
custom app is a dependency or part of this snapshot.

The ignored archive and extracted source freeze the reference independently of
updates to the original bench. Verify with:

```sh
python3 tools/check_reference.py
```

The archive contains tracked framework source and notices. Restore the
archive from a trusted Frappe Git clone using these commands from the
Emerald root:

```sh
frappe_checkout=/path/to/frappe
frappe_commit=$(python3 -c 'import json; print(json.load(open("reference/frappe.lock.json"))["framework"]["commit"])')
git -C "$frappe_checkout" archive --format=tar.gz \
  --output="$PWD/reference/frappe.tar.gz" "$frappe_commit"
python3 tools/check_reference.py --extract
```

The archive must match its locked hash. Git archive tooling differences may
affect compressed bytes. Git 2.43.0 reproduced the current locked archive.
If your tooling produces different bytes, obtain the exact verified archive
from the maintainer or investigate the tool and commit/tree identity.
Source repinning requires a separate review.

This freezes source only. Dependency manifest hashes describe source inputs.
Go/PostgreSQL and runtime choices are tracked in the design documents.

## M1-B native reference

Run from the repository root as an unprivileged Linux user. Use a prepared
Frappe v16 bench with `env/bin/python`, installed dependencies, and a
clean `apps/frappe` checkout at the locked commit. The source archive
alone supports source inspection. The native oracle also needs
PostgreSQL 16 tools, `/usr/bin/redis-server`, and local socket access.
Set the following paths if your machine differs from the defaults
`/home/frappe/frappe-bench-v16` and `/usr/lib/postgresql/16/bin`.
Use the same paths for the lifetime of an oracle runtime.

```sh
export EMERALD_REFERENCE_BENCH=/path/to/frappe-bench-v16
export EMERALD_REFERENCE_PG_BIN=/usr/lib/postgresql/16/bin
python3 tools/reference.py up
python3 tools/reference.py check
python3 tools/reference.py down
```

`info` shows loopback ports, process status and the provenance path. `down`
stops owned processes and keeps their data and logs. `reset` stops them, removes
the project-owned `.cache/reference` directory and creates fresh sites and
credentials. Save any diagnostic logs you need before resetting.

The launcher keeps PostgreSQL, Redis, the HTTP server, sites, credentials and
logs under the private reference directory. The sites install Frappe and the
project fixture. The original bench's sites and services are outside this
runtime. Provenance records observed versions, installed apps, package inventory
and settings/fixture hashes in `.cache/reference/provenance.json`. The Docker
image lock is separate. These local observations cover the native fixture
checks and provide inputs for later Emerald differential tests.

## M1-A image preflight

Python is reference/test infrastructure only. It is not an Emerald production
backend, worker or script runtime dependency.

runtime.lock.json records image-only linux/amd64 metadata. Application dependencies, system packages, settings, fixtures and startup remain incomplete. Run
python3 tools/check_oracle.py --lock-only to validate lock files offline, or
python3 tools/check_oracle.py to additionally check Docker CLI, Compose version
and daemon platform. It does not pull or execute images, verify registry
provenance, or establish oracle startup or parity.

The pinned Frappe setup action installs redis-server without an exact server
version. Its CI setup includes fontconfig, libjpeg-turbo8, xfonts-75dpi and a
Jammy wkhtmltox package; this does not authorize adding Jammy packages to the
Trixie oracle image. Frappe PDF routing supports Chrome plus stored Typst,
WeasyPrint and PlutoPrint paths, while legacy wkhtmltopdf checks include the qt
variant. System packages, fonts, renderer binaries, exact engines and output
compatibility are deferred to an approved PDF evaluation; no renderer was
installed or evaluated in M1-A. Go may invoke selected binaries directly without
Python wrappers, subject to later compatibility approval.

## M1-C response comparison

The Go checker is a standalone module in `tools/refcheck/`. From the repository
root, build it and start the disposable reference sites:

```sh
refcheck_bin=$(mktemp -d)/refcheck
go -C tools/refcheck build -o "$refcheck_bin" .
python3 tools/reference.py up
```

Use the web port reported by `up` in place of `PORT`. Capture the same request
twice and compare the results:

```sh
capture_dir=$(mktemp -d)
for name in first second; do
  "$refcheck_bin" capture -url http://127.0.0.1:PORT/api/method/frappe.ping \
    -host reference-a.test -scenario ping -source-lock reference/frappe.lock.json \
    -runtime .cache/reference/provenance.json -out "$capture_dir/$name.json"
done
"$refcheck_bin" compare -expected "$capture_dir/first.json" -actual "$capture_dir/second.json"
python3 tools/reference.py down
```

Captures record the request and its provenance. Comparison checks status,
content type and exact response bytes. A mismatch exits with a nonzero status.
