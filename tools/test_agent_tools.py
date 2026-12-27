"""Exercise the local workflow without invoking a live model or touching user records."""

from contextlib import redirect_stderr, redirect_stdout
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import tomllib
import unittest
from unittest.mock import patch

if __package__:
    from . import agent_run, agent_usage as usage
else:
    import agent_run
    import agent_usage as usage


class AgentToolsTests(unittest.TestCase):
    """Use a private journal and synthetic CLI events per test."""

    def setUp(self):
        """Keep all measurements in a temporary directory."""
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.enterContext(patch.object(usage, "JOURNAL", Path(temp.name) / "features.jsonl"))
        self.worker = self.enterContext(patch.object(agent_run.subprocess, "run"))
        self.events = json.dumps({
            "type": "turn.completed",
            "usage": {"input_tokens": 100, "cached_input_tokens": 80,
                      "output_tokens": 10, "reasoning_output_tokens": 4},
        })
        self.worker.return_value = subprocess.CompletedProcess([], 0, stdout=self.events)
        self.cli("start")

    def cli(self, *args, data=""):
        """Invoke the accounting entry point in memory."""
        output = io.StringIO()
        with patch.object(sys, "argv", ["agent_usage.py", "sample", *args]), \
                patch.object(sys, "stdin", io.StringIO(data)), \
                redirect_stdout(output), redirect_stderr(io.StringIO()):
            usage.main()
        return json.loads(output.getvalue()) if output.getvalue() else None

    def test_explicit_tier_and_no_parallel_launch(self):
        """Reject unknown or absent tiers, empty input and a second active writer."""
        for flags in ([], ["--approved-tier", "auto"]):
            with patch.object(sys, "argv", ["agent_run.py", "sample", *flags]), \
                    redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                agent_run.main()
        with self.assertRaises(ValueError):
            agent_run.run("sample", "simple", " ")
        with usage.journal("sample"), self.assertRaises(ValueError):
            agent_run.run("sample", "complex", "example")
        self.worker.assert_not_called()

    def test_models_and_options(self):
        """Pin the approved CLI pair for each tier and check disabled built-ins."""
        config = tomllib.loads((usage.ROOT / ".codex/config.toml").read_text())
        self.assertFalse(config["agents"]["enabled"])
        self.assertEqual(config["agents"]["max_concurrent_threads_per_session"], 1)
        self.assertEqual((config["model"], config["model_reasoning_effort"]), ("gpt-6.3-astra", "medium"))
        for tier, model, effort in (("simple", "gpt-6-luna", "low"),
                                    ("complex", "gpt-6-luna", "medium"),
                                    ("difficult", "gpt-6.2-sol", "medium")):
            cmd = agent_run.command(tier)
            self.assertEqual(cmd[cmd.index("--model") + 1], model)
            self.assertIn(f'model_reasoning_effort="{effort}"', cmd)
            self.assertIn("--json", cmd)
            self.assertIn("--ephemeral", cmd)

    def test_attempts_and_privacy(self):
        """Count corrections once and keep prompts and raw responses out of the journal."""
        private = json.dumps({"type": "item.completed", "item": {"type": "agent_message", "text": "PRIVATE"}})
        self.worker.return_value.stdout = private + "\n" + self.events
        with redirect_stdout(io.StringIO()):
            agent_run.run("sample", "complex", "SECRET")
            agent_run.run("sample", "complex", "SECRET")
        raw = usage.JOURNAL.read_text()
        self.assertNotIn("SECRET", raw)
        self.assertNotIn("PRIVATE", raw)
        result = self.cli("report")
        self.assertEqual(result["implementation_attempts"], 2)
        self.assertEqual(result["observed"]["uncached_input_tokens"], 40)
        self.assertIsNone(result["total_feature_tokens"])

    def test_failure_never_retries(self):
        """A failed CLI turn cannot silently fall back or count as full coverage."""
        self.worker.return_value = subprocess.CompletedProcess([], 1, stdout='{"type":"turn.failed"}')
        with self.assertRaises(ValueError):
            agent_run.run("sample", "simple", "test")
        self.worker.assert_called_once()
        result = self.cli("report")
        self.assertEqual(result["implementation_attempts"], 1)
        self.assertIsNone(result["observed"]["input_tokens"])
        self.cli("abandon")
        with self.assertRaises(ValueError):
            agent_run.run("sample", "simple", "test")
        self.worker.assert_called_once()

    def test_matching_verification_and_usage(self):
        """Require the final verdict and avoid counting cached or reasoning tokens twice."""
        fingerprint = "a" * 64
        self.cli("verify", "FAIL", fingerprint)
        with self.assertRaises(SystemExit):
            self.cli("complete", fingerprint)
        agent_run.run("sample", "complex", "test")
        self.cli("verify", "PASS", fingerprint)
        with self.assertRaises(SystemExit):
            self.cli("complete", "b" * 64)
        args = ("import-run", "coordinator", "run-1", "--model", "gpt-6.3-astra", "--effort", "medium")
        self.cli(*args, data=self.events)
        with self.assertRaises(SystemExit):
            self.cli(*args, data=self.events)
        result = self.cli("complete", fingerprint, "--full-coverage")
        self.assertEqual(result["total_feature_tokens"], 220)
        self.assertEqual(result["verification_passes"], 2)
        self.assertEqual(result["observed"]["reasoning_output_tokens"], 8)
        self.assertIsNotNone(result["elapsed_seconds"])

    def test_correction_invalidates_previous_verdict(self):
        """Keep blocked work visible and require verification after a correction."""
        fingerprint = "f" * 64
        self.cli("verify", "BLOCKED", fingerprint)
        self.assertEqual(self.cli("report")["status"], "blocked")
        self.cli("verify", "PASS", fingerprint)
        agent_run.run("sample", "simple", "correction")
        with self.assertRaises(SystemExit):
            self.cli("complete", fingerprint)

    def test_missing_counters(self):
        """Preserve unknown fields across turns and keep incomplete totals unset."""
        missing = '{"type":"turn.completed","usage":{"input_tokens":30,"output_tokens":5}}'
        counts, ok = usage.read_usage([self.events, missing])
        self.assertTrue(ok)
        self.assertEqual(counts["input_tokens"], 130)
        self.assertIsNone(counts["uncached_input_tokens"])
        self.assertIsNone(counts["reasoning_output_tokens"])
        self.cli("verify", "NOT_APPLICABLE", "c" * 64)
        result = self.cli("complete", "c" * 64, "--full-coverage")
        self.assertIsNone(result["total_feature_tokens"])


if __name__ == "__main__":
    unittest.main()
