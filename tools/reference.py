#!/usr/bin/env python3
"""Run the isolated, framework-only native reference."""
import argparse
import contextlib
import fcntl
import hashlib
import http.cookiejar
import json
import os
from pathlib import Path
import secrets
import select
import shlex
import shutil
import signal
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

PROJECT = Path(__file__).resolve().parents[1]
CACHE = PROJECT / ".cache"
ROOT = CACHE / "reference"
SITES = ROOT / "sites"
PGDATA = ROOT / "postgres"
LOGS = ROOT / "logs"
STATE = ROOT / "state.json"
REDIS_CONFIG = ROOT / "redis.conf"
FIXTURE = PROJECT / "tools/reference_fixture"
BENCH = Path(os.environ.get("EMERALD_REFERENCE_BENCH", "/home/frappe/frappe-bench-v16")).expanduser().resolve()
PYTHON = BENCH / "env/bin/python"
FRAMEWORK = BENCH / "apps/frappe"
PG = Path(os.environ.get("EMERALD_REFERENCE_PG_BIN", "/usr/lib/postgresql/16/bin")).expanduser().resolve()
REDIS = Path("/usr/bin/redis-server")
HOST = "127.0.0.1"
SITE_NAMES = ("reference-a.test", "reference-b.test")
APP_NAMES = ["frappe", "emerald_reference"]
SYSTEM_ENV = {"HOME", "LANG", "LC_ALL", "LC_CTYPE", "PATH", "USER", "LOGNAME"}


# Build a subprocess environment that keeps the native oracle in Emerald's isolated paths.
def environment():
    env = {key: os.environ[key] for key in SYSTEM_ENV if key in os.environ}
    env.update(
        PATH=f"{PG}:/usr/bin:/bin",
        FRAPPE_BENCH_ROOT=str(ROOT),
        SITES_PATH=str(SITES),
        PYTHONDONTWRITEBYTECODE="1",
        PYTHONPATH=str(FIXTURE),
        XDG_CACHE_HOME=str(ROOT / "xdg-cache"),
        CI="1",
    )
    return env


# Execute a reference command with captured or logged output and optional exit checking.
def run(args, cwd=PROJECT, env=None, log=None, check=True, input_text=None):
    with contextlib.ExitStack() as stack:
        output = stack.enter_context(log.open("ab")) if log else subprocess.PIPE
        result = subprocess.run(
            [str(arg) for arg in args],
            cwd=cwd,
            env=env if env is not None else environment(),
            stdout=output,
            stderr=subprocess.STDOUT,
            text=True,
            input=input_text,
            check=False,
        )
    if check and result.returncode:
        where = str(log) if log else result.stdout.strip()
        raise RuntimeError(f"{args[0]} exited with {result.returncode}. {where}")
    return result


# Publish an updated state or provenance file through an atomic replacement.
def write_json(path, data):
    temporary = path.with_suffix(".tmp")
    temporary.write_text(json.dumps(data, indent=2, sort_keys=True) + "\n")
    temporary.replace(path)


# Read the persisted runtime state created by oracle startup.
def load_state():
    if not STATE.is_file():
        raise RuntimeError("No native reference state. Run up first.")
    return json.loads(STATE.read_text())


# Require a private, locally owned cache without symlinked root paths.
def private_root():
    if CACHE.is_symlink() or ROOT.is_symlink():
        raise RuntimeError("Reference cache paths must be real directories.")
    if ROOT.exists() and (ROOT.stat().st_uid != os.getuid() or ROOT.stat().st_mode & 0o077):
        raise RuntimeError(f"Reference directory must be private and owned by this user. {ROOT}")


# Reserve three loopback ports while choosing distinct service endpoints.
def port_numbers():
    with contextlib.ExitStack() as stack:
        listeners = [stack.enter_context(socket.socket()) for _ in range(3)]
        for listener in listeners:
            listener.bind((HOST, 0))
        return [listener.getsockname()[1] for listener in listeners]


# Check that the installed Frappe source matches the frozen commit and has no local edits.
def framework_identity():
    lock = json.loads((PROJECT / "reference/frappe.lock.json").read_text())
    command = [
        "git", "--no-optional-locks", "-c", f"safe.directory={FRAMEWORK}",
        "-C", FRAMEWORK,
    ]
    commit = run([*command, "rev-parse", "HEAD"]).stdout.strip()
    if commit != lock["framework"]["commit"]:
        raise RuntimeError(f"Installed Frappe commit differs from the source lock. {commit}")
    if run([*command, "status", "--porcelain", "--untracked-files=all"]).stdout.strip():
        raise RuntimeError("Installed Frappe checkout has local changes.")
    return commit


# Create the private site layout, service settings, and credentials for a new native oracle.
def configure():
    ROOT.mkdir(exist_ok=True)
    for path in (SITES, LOGS, ROOT / "apps", ROOT / "socket", ROOT / "redis"):
        path.mkdir(exist_ok=True)
    for name, source in (("frappe", FRAMEWORK), ("emerald_reference", FIXTURE)):
        link = ROOT / "apps" / name
        if not link.is_symlink() or link.readlink() != source:
            link.symlink_to(source, target_is_directory=True)
    (SITES / "apps.txt").write_text("\n".join(APP_NAMES) + "\n")
    postgres, redis, web = port_numbers()
    state = {
        "postgres": postgres, "redis": redis, "web": web,
        "root_password": secrets.token_hex(24),
        "sites": {
            site: {
                "db": f"emerald_ref_{suffix}",
                "db_password": secrets.token_hex(24),
                "admin_password": secrets.token_hex(24),
            }
            for site, suffix in zip(SITE_NAMES, ("a", "b"), strict=True)
        },
        "provisioned": False,
    }
    write_json(SITES / "common_site_config.json", {
        "redis_cache": f"redis://{HOST}:{redis}/0",
        "redis_queue": f"redis://{HOST}:{redis}/1",
        "webserver_port": web,
    })
    REDIS_CONFIG.write_text(
        f"bind {HOST}\nport {redis}\nprotected-mode yes\n"
        f'dir "{ROOT / "redis"}"\n'
        "daemonize no\nsupervised no\nset-proc-title no\nsave \"\"\nappendonly no\n"
    )
    write_json(STATE, state)
    return state


# Find the PID file for an oracle process, including the services that own their files.
def process_pidfile(name):
    return {
        "postgres": PGDATA / "postmaster.pid",
        "flow": ROOT / "flow-server/daemon.pid",
    }.get(name, ROOT / f"{name}.pid")


# Remove a stale PID file only if it still describes the observed process.
def discard_pidfile(name, pid):
    pidfile = process_pidfile(name)
    try:
        recorded_pid = int(pidfile.read_text().splitlines()[0])
    except (FileNotFoundError, ValueError, IndexError):
        return
    if recorded_pid == pid:
        pidfile.unlink(missing_ok=True)


# Parse a service PID and reject unsafe or malformed values.
def process_pid(name):
    pidfile = process_pidfile(name)
    try:
        pid = int(pidfile.read_text().splitlines()[0])
    except FileNotFoundError:
        return None
    except (ValueError, IndexError) as error:
        raise RuntimeError(f"Invalid PID file. {pidfile}") from error
    if pid <= 1:
        raise RuntimeError(f"Unsafe PID in {pidfile}")
    return pid


# Open a process descriptor only after verifying the executable and oracle-specific arguments.
@contextlib.contextmanager
def owned_process(name):
    pid = process_pid(name)
    if pid is None:
        yield None
        return
    try:
        descriptor = os.pidfd_open(pid)
    except ProcessLookupError:
        discard_pidfile(name, pid)
        yield None
        return
    try:
        expected = {
            "postgres": (PG / "postgres", ["-D", str(PGDATA)]),
            "redis": (REDIS, [str(REDIS_CONFIG)]),
            "web": (PYTHON, [str(PROJECT / "tools/reference.py"), "_serve", str(ROOT)]),
            "flow": (PYTHON, [str(PYTHON.parent / "flow"), "serve", "--uds",
                              str(ROOT / "flow-server/flow.sock"), "--data-dir",
                              str(SITES / "flow-server/data")]),
        }
        binary, required = expected[name]
        path = Path(f"/proc/{pid}")
        try:
            args = (path / "cmdline").read_bytes().rstrip(b"\0").split(b"\0")
        except FileNotFoundError:
            discard_pidfile(name, pid)
            yield None
            return
        # Service-specific arguments distinguish this oracle from another
        # process using the same executable.
        if args[1:1 + len(required)] != [
            os.fsencode(arg) for arg in required
        ]:
            discard_pidfile(name, pid)
            yield None
            return
        try:
            exe = (path / "exe").resolve(strict=True)
        except FileNotFoundError:
            discard_pidfile(name, pid)
            yield None
            return
        if exe != binary.resolve(strict=True):
            raise RuntimeError(f"Cannot identify PID {pid} as owned reference {name}.")
        yield descriptor
    finally:
        os.close(descriptor)


# Check whether the requested loopback port accepts connections.
def connected(port):
    try:
        with socket.create_connection((HOST, port), timeout=0.5):
            return True
    except OSError:
        return False


# Wait for the expected service port and detect early process exit.
def wait_for_listener(name, port, process=None):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if process is not None and process.poll() is not None:
            break
        with owned_process(name) as descriptor:
            if descriptor is not None and connected(port):
                return
        time.sleep(0.15)
    raise RuntimeError(f"Reference {name} failed to listen. See {LOGS}.")


# Launch an oracle process with output directed to its private log.
def spawn(name, args, cwd):
    with (LOGS / f"{name}.log").open("ab") as output:
        process = subprocess.Popen(
            [str(arg) for arg in args], cwd=cwd, env=environment(),
            stdin=subprocess.DEVNULL, stdout=output, stderr=output,
            start_new_session=True,
        )
    (ROOT / f"{name}.pid").write_text(f"{process.pid}\n")
    return process


# Initialize or start Emerald's private PostgreSQL cluster.
def start_postgres(state):
    with owned_process("postgres") as descriptor:
        if descriptor is not None:
            return
    if not (PGDATA / "PG_VERSION").exists():
        password_file = ROOT / "postgres-password"
        password_file.write_text(state["root_password"] + "\n")
        try:
            run([
                PG / "initdb", "-D", PGDATA, "-U", "postgres",
                "--auth=scram-sha-256", "--encoding=UTF8", "--no-locale",
                f"--pwfile={password_file}",
            ], log=LOGS / "postgres-init.log")
        finally:
            password_file.unlink()
    options = shlex.join([
        "-h", HOST, "-p", str(state["postgres"]), "-k", str(ROOT / "socket"),
    ])
    run([
        PG / "pg_ctl", "-D", PGDATA, "-l", LOGS / "postgres.log", "-o", options,
        "-w", "-t", "30", "start",
    ], log=LOGS / "postgres-control.log")
    wait_for_listener("postgres", state["postgres"])


# Start a named oracle service after checking it owns the requested endpoint.
def start_process(name, args, cwd, port):
    with owned_process(name) as descriptor:
        if descriptor is not None:
            return
    if connected(port):
        raise RuntimeError(f"Port {port} is already in use. Reset to allocate new ports.")
    process = spawn(name, args, cwd)
    wait_for_listener(name, port, process)


# Invoke Frappe's bench helper using the pinned interpreter and isolated sites.
def bench(*args, **kwargs):
    return run([PYTHON, "-m", "frappe.utils.bench_helper", "frappe", *args], cwd=SITES, **kwargs)


# Run SQL against the oracle database using its scoped credentials.
def psql(state, database, username, password, sql, *, check=True):
    env = environment()
    env["PGPASSWORD"] = password
    return run([
        PG / "psql", "-X", "-w", "-v", "ON_ERROR_STOP=1", "-At",
        "-h", HOST, "-p", state["postgres"], "-d", database, "-U", username, "-c", sql,
    ], env=env, check=check)


# Install the pinned framework and fixture app into the two isolated sites.
def provision(state):
    for name in SITE_NAMES:
        if (SITES / name).exists():
            raise RuntimeError("Site provisioning was interrupted. Inspect its logs and run reset.")
    for name in SITE_NAMES:
        site = state["sites"][name]
        print(f"Creating {name}", flush=True)
        log = LOGS / f"{name}.log"
        site_environment = environment()
        site_environment["PGPASSWORD"] = site["db_password"]
        run(
            [
                PYTHON, "-c",
                "import json, sys, frappe.database as database; "
                "from frappe.commands.site import new_site; "
                "get_command = database.get_command; "
                "database.get_command = lambda *args, **kwargs: get_command(*args, **(kwargs | {'password': None})); "
                "new_site.main(args=sys.argv[1:], default_map=json.load(sys.stdin))",
                name, "--db-type", "postgres", "--db-host", HOST,
                "--db-port", state["postgres"], "--db-name", site["db"],
                "--db-root-username", "postgres", "--install-app", "emerald_reference",
            ],
            cwd=SITES,
            env=site_environment,
            input_text=json.dumps({
                "db_password": site["db_password"],
                "db_root_password": state["root_password"],
                "admin_password": site["admin_password"],
            }),
            log=log,
        )
    for database in ("emerald_ref_a", "emerald_ref_b"):
        psql(state, "postgres", "postgres", state["root_password"],
             f"REVOKE CONNECT ON DATABASE {database} FROM PUBLIC")
    state["provisioned"] = True
    write_json(STATE, state)


# Hash a local file for the runtime provenance record.
def sha256(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


# Record the actual interpreter, packages, service versions, and fixture inputs used by the oracle.
def record_runtime(commit):
    versions = {}
    for name, binary in (("python", PYTHON), ("postgres", PG / "postgres"), ("redis", REDIS)):
        versions[name] = run([binary, "--version"]).stdout.strip()
    probe = (
        "import frappe, importlib.metadata as m, json, pathlib, sys; "
        "print(json.dumps({'python':sys.version, 'frappe':m.version('frappe'), "
        "'frappe_path':str(pathlib.Path(frappe.__file__).resolve()), "
        "'packages':sorted([d.metadata['Name'], d.version] for d in m.distributions())}))"
    )
    packages = json.loads(run([PYTHON, "-c", probe], cwd=SITES).stdout)
    expected_path = FRAMEWORK / "frappe/__init__.py"
    if Path(packages["frappe_path"]) != expected_path:
        raise RuntimeError(f"Installed Python did not load {expected_path}.")
    files = [SITES / "apps.txt", SITES / "common_site_config.json"]
    files.extend(SITES / name / "site_config.json" for name in SITE_NAMES)
    files.extend(path for path in FIXTURE.rglob("*") if path.is_file() and "__pycache__" not in path.parts)
    write_json(ROOT / "provenance.json", {
        "framework_commit": commit,
        "versions": versions,
        "python_environment": packages,
        "files_sha256": {str(path.relative_to(PROJECT)): sha256(path) for path in sorted(files)},
        "installed_apps": installed_apps(),
    })


# Read the installed apps for the two provisioned oracle sites.
def installed_apps():
    apps = {}
    for name in SITE_NAMES:
        result = bench("--site", name, "execute", "frappe.get_installed_apps")
        apps[name] = json.loads(result.stdout.strip().splitlines()[-1])
        require(apps[name] == APP_NAMES, f"Unexpected installed apps on {name}.")
    return apps


# Start or resume the native oracle and record its runtime identity.
def up():
    commit = framework_identity()
    state = load_state() if STATE.exists() else configure()
    start_postgres(state)
    start_process("redis", [REDIS, REDIS_CONFIG], ROOT, state["redis"])
    if not state["provisioned"]:
        provision(state)
    for name in SITE_NAMES:
        bench("--site", name, "execute", "emerald_reference.seed.apply", log=LOGS / f"{name}.log")
    record_runtime(commit)
    start_process(
        "web", [PYTHON, Path(__file__).resolve(), "_serve", ROOT, state["web"]],
        SITES, state["web"],
    )
    info()


# Signal only the verified process owned by the named oracle service.
def stop(name):
    pid = process_pid(name)
    with owned_process(name) as descriptor:
        if descriptor is None:
            return
        try:
            signal.pidfd_send_signal(descriptor, signal.SIGINT if name == "postgres" else signal.SIGTERM)
        except ProcessLookupError:
            return
        poller = select.poll()
        poller.register(descriptor, select.POLLIN)
        if not poller.poll(30_000):
            raise RuntimeError(f"Timed out stopping reference {name}.")
    discard_pidfile(name, pid)


# Stop the native oracle services while retaining their project-owned data.
def down():
    for name in ("web", "flow", "redis", "postgres"):
        stop(name)
    for path in (ROOT / "flow-server/daemon.pid", ROOT / "flow-server/flow.sock"):
        path.unlink(missing_ok=True)


# Recreate the isolated oracle using fresh local data and credentials.
def reset():
    down()
    if ROOT.exists():
        shutil.rmtree(ROOT)
    up()


class NoRedirect(urllib.request.HTTPRedirectHandler):
    # Disable redirect following so the probe can compare the original responses.
    def redirect_request(self, *args, **kwargs):
        return None


# Send a loopback HTTP request with the specified oracle site hostname.
def request(client, port, host, path, data=None):
    req = urllib.request.Request(
        f"http://{HOST}:{port}{path}",
        data=None if data is None else urllib.parse.urlencode(data).encode(),
        headers={"Host": host},
    )
    try:
        with client.open(req, timeout=30) as response:
            return response.status, response.read()
    except urllib.error.HTTPError as error:
        with error:
            return error.code, error.read()


# Report a failed native acceptance condition.
def require(condition, error):
    if not condition:
        raise RuntimeError(error)


# Exercise the two oracle sites, including authentication, site data, and routing.
def check():
    state = load_state()
    require(state["provisioned"], "Reference sites have not been provisioned.")
    for name in ("postgres", "redis", "web"):
        with owned_process(name) as descriptor:
            require(descriptor is not None, f"Reference {name} is down.")
    installed_apps()
    for name, other in zip(SITE_NAMES, reversed(SITE_NAMES), strict=True):
        site = state["sites"][name]
        own = psql(state, site["db"], site["db"], site["db_password"],
                   "SELECT current_database() || ':' || current_user").stdout.strip()
        require(own == f"{site['db']}:{site['db']}", f"Incorrect database identity on {name}.")
        cross = psql(state, state["sites"][other]["db"], site["db"], site["db_password"],
                     "SELECT current_database()", check=False)
        require(cross.returncode != 0 and "permission denied for database" in cross.stdout,
                f"Expected database CONNECT denial for {name} on {other}.")
        client = urllib.request.build_opener(
            urllib.request.ProxyHandler({}), NoRedirect(),
            urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()),
        )
        # Decode a response from the current site using its authenticated fixture client.
        def get_json(path, data=None):
            status, body = request(client, state["web"], name, path, data)
            require(status == 200, f"{name} {path} returned HTTP {status}. See {LOGS / 'web.log'}.")
            return json.loads(body)
        require(get_json("/api/method/frappe.ping")["message"] == "pong", f"Incorrect ping on {name}.")
        login = get_json("/api/method/login", {"usr": "Administrator", "pwd": site["admin_password"]})
        require(login["message"] == "Logged In", f"Login failed on {name}.")
        doc = get_json("/api/resource/Reference%20Probe/shared")["data"]
        require(doc["name"] == "shared" and doc["marker"] == name, f"Incorrect document on {name}.")
        anonymous = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
        status, body = request(anonymous, state["web"], name, "/files/reference-probe.txt")
        require(status == 200 and body == (name + "\n").encode(), f"Incorrect file on {name}.")
        marker = get_json("/api/method/emerald_reference.seed.cache_marker")["message"]
        require(marker == name, f"Incorrect Redis cache marker on {name}.")
        print(f"PASS {name} database role, ping, login, document, public file and Redis cache")
    client = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    status, _ = request(client, state["web"], "unknown.test", "/api/method/frappe.ping")
    require(status == 404, f"Unknown Host returned {status}, expected 404.")
    print("PASS unknown Host rejected")


# Print the private oracle location, service status, and provenance path.
def info():
    state = load_state()
    print(f"Reference directory {ROOT}")
    for name in ("postgres", "redis", "web"):
        with owned_process(name) as descriptor:
            status = "running" if descriptor is not None else "stopped"
        print(f"{name} {HOST}:{state[name]} {status}")
    print("Sites " + ", ".join(SITE_NAMES))
    print(f"Runtime provenance {ROOT / 'provenance.json'}")


# Run the Frappe HTTP application from the isolated sites directory.
def serve(root, port):
    require(Path(root) == ROOT and Path.cwd() == SITES, "Incorrect reference server location.")
    import frappe.app
    from werkzeug.serving import run_simple
    run_simple(
        HOST, port, frappe.app.application_with_statics(),
        use_debugger=False, use_reloader=False, threaded=True,
    )


# Dispatch native oracle lifecycle and acceptance commands.
def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=("up", "check", "reset", "down", "info"))
    args = parser.parse_args()
    os.umask(0o077)
    private_root()
    CACHE.mkdir(exist_ok=True)
    descriptor = os.open(CACHE / "reference.lock", os.O_CREAT | os.O_NOFOLLOW | os.O_RDWR, 0o600)
    with os.fdopen(descriptor, "w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        private_root()
        {"up": up, "check": check, "reset": reset, "down": down, "info": info}[args.command]()


if __name__ == "__main__":
    try:
        if len(sys.argv) == 4 and sys.argv[1] == "_serve":
            serve(sys.argv[2], int(sys.argv[3]))
        else:
            main()
    except (OSError, RuntimeError, ValueError, KeyError) as error:
        sys.exit(f"Reference error: {error}")
