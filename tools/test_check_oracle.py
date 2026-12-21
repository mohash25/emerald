import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
TOOL = ROOT / "tools/check_oracle.py"
LOCK = ROOT / "reference/runtime.lock.json"
SOURCE = ROOT / "reference/frappe.lock.json"

class OraclePreflightTests(unittest.TestCase):
    # Create isolated lock inputs and command fixtures for each validation test.
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.dir = Path(self.tmp.name)
        self.lock, self.source = self.dir / "runtime.json", self.dir / "source.json"
        self.log = self.dir / "docker.log"
        self.data = json.loads(LOCK.read_text())
        self.source.write_text(SOURCE.read_text())
        self.write_lock()

    # Remove the test's temporary lock and command files.
    def tearDown(self):
        self.tmp.cleanup()

    # Write the mutated image lock used by the next test invocation.
    def write_lock(self):
        self.lock.write_text(json.dumps(self.data))

    # Invoke the oracle checker as a subprocess and capture its exit status and output.
    def run_tool(self, *args, docker=None, timeout=0.3):
        env = os.environ.copy()
        env["PATH"] = str(docker) + os.pathsep + env.get("PATH", "") if docker else str(self.dir / "empty")
        env["DOCKER_LOG"] = str(self.log)
        return subprocess.run([sys.executable, str(TOOL), "--lock", str(self.lock),
                               "--source-lock", str(self.source), "--timeout", str(timeout), *args],
                              env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)

    # Verify offline image lock validation without claiming a complete oracle runtime.
    def test_lock_only_passes_and_reports_incomplete_image_lock(self):
        r = self.run_tool("--lock-only")
        self.assertEqual(r.returncode, 0, r.stdout)
        report = json.loads(r.stdout)
        self.assertFalse(report["oracle_ready"])
        self.assertFalse(report["runtime_pinned"])
        self.assertTrue(report["images_pinned"])
        self.assertTrue(report["image_metadata_only"])
        self.assertFalse(report["executed_images"])

    # Reject incompatible and malformed image lock entries.
    def test_invalid_lock_cases_fail_closed(self):
        cases = [
            ("missing component", lambda d: d["images"].pop()),
            ("mutable tag", lambda d: d["images"][0].update(tag="docker.io/library/golang:latest")),
            ("mutable image ref", lambda d: d["images"][0].update(image_ref=d["images"][0]["tag"])),
            ("bad digest", lambda d: d["images"][0].update(digest="sha256:short")),
            ("wrong platform", lambda d: d["images"][0].update(platform="linux/arm64")),
            ("wrong version", lambda d: d["images"][0].update(version="3.13.0")),
            ("wrong source", lambda d: d["source"].update(commit="0" * 40)),
        ]
        for label, mutate in cases:
            with self.subTest(label=label):
                self.data = json.loads(LOCK.read_text())
                mutate(self.data)
                self.write_lock()
                r = self.run_tool("--lock-only")
                self.assertEqual(r.returncode, 1)
                self.assertEqual(json.loads(r.stdout)["status"], "FAIL")

    # Reject malformed root values, ambiguous JSON keys, and absent input files.
    def test_malformed_roots_duplicate_keys_and_missing_files_fail(self):
        for payload in ("{", "null", "[]"):
            self.lock.write_text(payload)
            self.assertEqual(self.run_tool("--lock-only").returncode, 1)
        self.lock.write_text('{"x":1,"x":2}')
        self.assertEqual(self.run_tool("--lock-only").returncode, 1)
        for constant in ("NaN", "Infinity", "-Infinity"):
            with self.subTest(constant=constant):
                lock_text = LOCK.read_text().replace('"format_version": 1,', '"format_version": 1,\n  "ignored": ' + constant + ',')
                self.lock.write_text(lock_text)
                self.assertEqual(self.run_tool("--lock-only").returncode, 1)
                self.lock.write_text(LOCK.read_text())
                source_text = SOURCE.read_text().replace('"format_version": 1,', '"format_version": 1,\n  "ignored": ' + constant + ',')
                self.source.write_text(source_text)
                self.assertEqual(self.run_tool("--lock-only").returncode, 1)
        self.lock.write_text(LOCK.read_text())
        self.source.write_text(SOURCE.read_text())
        for source_root in ("null", "[]"):
            self.source.write_text(source_root)
            self.assertEqual(self.run_tool("--lock-only").returncode, 1)
        self.source.write_text(SOURCE.read_text())
        self.assertEqual(self.run_tool("--lock-only", "--source-lock", str(self.dir / "missing")).returncode, 1)
        self.assertEqual(self.run_tool("--lock-only", "--lock", str(self.dir / "missing")).returncode, 1)

    # Check argument validation for unsupported timeout values.
    def test_bad_timeout_is_rejected(self):
        for value in ("0", "-1", "nan", "inf", "1e200"):
            r = self.run_tool("--lock-only", "--timeout", value)
            self.assertEqual(r.returncode, 1)
            self.assertIn("at most 60 seconds", json.loads(r.stdout)["error"])
        bindir = self.fake_docker("echo should-not-run")
        r = self.run_tool(docker=bindir, timeout="1e200")
        self.assertEqual(r.returncode, 1)
        self.assertIn("at most 60 seconds", json.loads(r.stdout)["error"])
        self.assertFalse(self.log.exists())

    # Install a temporary Docker executable with the requested fixture behavior.
    def fake_docker(self, body):
        bindir = self.dir / "bin"
        bindir.mkdir(exist_ok=True)
        path = bindir / "docker"
        path.write_text('#!/bin/sh\nprintf "%s\\n" "$*" >> "$DOCKER_LOG"\n' + body)
        path.chmod(0o755)
        return bindir

    # Verify the preflight invokes only the expected Docker and Compose queries.
    def test_preflight_runs_only_exact_read_commands(self):
        bindir = self.fake_docker('''if [ "$1 $2 $3" = "compose version --short" ]; then echo v5.0.0; exit 0; fi
if [ "$1 $2" = "info --format" ]; then echo linux/x86_64; exit 0; fi
exit 1
''')
        r = self.run_tool(docker=bindir)
        self.assertEqual(r.returncode, 0, r.stdout)
        self.assertEqual(self.log.read_text().splitlines(), [
            "compose version --short", "info --format {{.OSType}}/{{.Architecture}}"
        ])
        self.assertEqual(json.loads(r.stdout)["docker"]["daemon_platform"], "linux/amd64")

    # Check that Compose and daemon failures omit private command output.
    def test_compose_and_unreachable_daemon_errors_are_redacted(self):
        cases = [
            ('echo SECRET_VALUE >&2; exit 1', ["compose version --short"]),
            ('''if [ "$1 $2 $3" = "compose version --short" ]; then echo v5.0.0; exit 0; fi
echo SECRET_VALUE >&2; exit 1''',
             ["compose version --short", "info --format {{.OSType}}/{{.Architecture}}"]),
        ]
        for body, commands in cases:
            self.log.write_text("")
            r = self.run_tool(docker=self.fake_docker(body))
            self.assertEqual(r.returncode, 1)
            self.assertNotIn("SECRET_VALUE", r.stdout + r.stderr)
            self.assertEqual(json.loads(r.stdout)["error"], "Docker preflight command failed")
            self.assertEqual(self.log.read_text().splitlines(), commands)
        self.log.write_text("")
        r = self.run_tool(docker=self.fake_docker("printf '\\377SECRET'; sleep 2"), timeout=0.05)
        self.assertEqual(r.returncode, 1)
        self.assertNotIn("SECRET", r.stdout + r.stderr)
        self.assertNotIn("\\377", r.stdout + r.stderr)
        self.assertEqual(json.loads(r.stdout)["error"], "Docker preflight command timed out")

    # Verify that a timed-out probe stops its child processes.
    def test_timeout_kills_command_tree(self):
        r = self.run_tool(docker=self.fake_docker("sleep 2; echo SECRET_VALUE"), timeout=0.05)
        self.assertEqual(r.returncode, 1)
        self.assertNotIn("SECRET_VALUE", r.stdout + r.stderr)
        self.assertEqual(json.loads(r.stdout)["error"], "Docker preflight command timed out")

    # Reject a Docker daemon whose architecture cannot run the pinned image platform.
    def test_wrong_daemon_architecture_fails(self):
        bindir = self.fake_docker('''if [ "$1 $2 $3" = "compose version --short" ]; then echo v5.0.0; exit 0; fi
echo linux/arm64; exit 0
''')
        r = self.run_tool(docker=bindir)
        self.assertEqual(r.returncode, 1)
        self.assertIn("platform", json.loads(r.stdout)["error"])

    # Report an unavailable Docker command without attempting a runtime startup.
    def test_missing_docker_is_reported(self):
        r = self.run_tool()
        self.assertEqual(r.returncode, 1)
        self.assertEqual(json.loads(r.stdout)["error"], "Docker CLI is unavailable")

if __name__ == "__main__":
    unittest.main()
