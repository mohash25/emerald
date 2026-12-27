"""Record local, feature-level Codex measurements without storing conversation data."""

import argparse
from contextlib import contextmanager
import fcntl
import json
from pathlib import Path
import re
import sys
import time

ROOT = Path(__file__).resolve().parents[1]
JOURNAL = ROOT / ".cache/agent-usage/features.jsonl"
TIERS = {
    "simple": ("gpt-6-luna", "low"),
    "complex": ("gpt-6-luna", "medium"),
    "difficult": ("gpt-6.2-sol", "medium"),
}
COUNTERS = ("input_tokens", "cached_input_tokens", "output_tokens", "reasoning_output_tokens")


def aggregate(samples):
    """Sum only complete counters. Cached and reasoning counts are subsets."""
    totals = {}
    for key in COUNTERS:
        values = [sample.get(key) for sample in samples]
        valid = values and all(type(v) is int and v >= 0 for v in values)
        totals[key] = sum(values) if valid else None
    inputs, cached = totals["input_tokens"], totals["cached_input_tokens"]
    totals["uncached_input_tokens"] = (
        inputs - cached if None not in (inputs, cached) and inputs >= cached else None
    )
    return totals


def read_usage(lines, show_result=False):
    """Consume only turn usage and optionally display the last public answer."""
    samples, answer, last = [], "", None
    incomplete = False
    for line in lines:
        try:
            event = json.loads(line)
        except ValueError:
            incomplete = True
            continue
        if not isinstance(event, dict):
            incomplete = True
            continue
        kind = event.get("type")
        if kind in ("turn.completed", "turn.failed", "turn.started"):
            last = kind
        if kind == "turn.completed":
            usage = event.get("usage")
            samples.append(usage if isinstance(usage, dict) else {})
        elif kind == "turn.failed":
            incomplete = True
        elif show_result and kind == "item.completed":
            item = event.get("item") or {}
            if item.get("type") == "agent_message":
                answer = item.get("text", "")
    if answer:
        print(answer)
    return aggregate(samples), last == "turn.completed" and not incomplete


def identifier(value):
    """Keep local feature and run labels short and free of paths."""
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}", value):
        raise ValueError("use a short feature or run ID")
    return value


@contextmanager
def journal(feature):
    """Serialize separate CLI launches and accounting within this checkout."""
    identifier(feature)
    JOURNAL.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    with JOURNAL.open("a+", encoding="utf-8") as stream:
        try:
            fcntl.flock(stream, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise ValueError("another Emerald launcher or recorder is active") from None
        stream.seek(0)
        rows = [r for r in map(json.loads, stream) if r["feature"] == feature]

        def record(kind, **fields):
            """Persist only explicitly selected metadata, including failed attempts."""
            if not rows and kind != "start":
                raise ValueError("record the feature start first")
            if rows and (kind == "start" or rows[-1]["event"] in ("complete", "abandon")):
                raise ValueError("use a unique feature ID for a new feature")
            row = dict(feature=feature, event=kind, at=int(time.time()), **fields)
            stream.write(json.dumps(row) + "\n")
            stream.flush()
            rows.append(row)

        yield rows, record


def report(rows):
    """Keep incomplete measurements separate from full feature totals."""
    if not rows:
        raise ValueError("unknown feature")
    end = rows[-1]
    attempts = [r for r in rows if r["event"] == "attempt"]
    runs = [r for r in rows if r["event"] == "usage"]
    totals = aggregate([r["counts"] for r in runs])
    measured = {r["run_id"] for r in runs if r["role"] == "implementation"}
    complete = (
        end.get("full", False)
        and all(r["run_id"] in measured for r in attempts)
        and all(r["ok"] for r in runs)
        and any(r["role"] == "coordinator" for r in runs)
        and totals["input_tokens"] is not None
        and totals["output_tokens"] is not None
    )
    verdict = next((r for r in reversed(rows) if r["event"] == "verify"), {})
    status = end["event"] if end["event"] in ("complete", "abandon") else "open"
    if status == "open" and verdict.get("result") == "BLOCKED":
        status = "blocked"
    return dict(
        feature=end["feature"], status=status, last_verdict=verdict.get("result"),
        fingerprint=verdict.get("fingerprint"), implementation_attempts=len(attempts),
        verification_passes=sum(r["event"] == "verify" for r in rows),
        elapsed_seconds=end["at"] - rows[0]["at"] if end["event"] == "complete" else None,
        implementation_tiers=[r["tier"] for r in attempts],
        observed=totals, coverage="full" if complete else "partial",
        total_feature_tokens=totals["input_tokens"] + totals["output_tokens"] if complete else None,
    )


def main():
    """Record milestones and optionally import distinct, attributable CLI runs."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("feature")
    commands = parser.add_subparsers(dest="action", required=True)
    for action in ("start", "abandon", "report"):
        commands.add_parser(action)
    verify = commands.add_parser("verify")
    verify.add_argument("result", choices=("PASS", "FAIL", "BLOCKED", "NOT_APPLICABLE"))
    verify.add_argument("fingerprint")
    finish = commands.add_parser("complete")
    finish.add_argument("fingerprint")
    finish.add_argument("--full-coverage", action="store_true")
    add = commands.add_parser("import-run")
    add.add_argument("role", choices=("coordinator", "reviewer", "git"))
    add.add_argument("run_id")
    add.add_argument("--model", required=True, choices=["gpt-6.3-astra"])
    add.add_argument("--effort", required=True, choices=["low", "medium"])
    args = parser.parse_args()
    try:
        with journal(args.feature) as (rows, record):
            if args.action in ("verify", "complete") and not re.fullmatch("[a-f0-9]{64}", args.fingerprint):
                raise ValueError("expected the SHA-256 candidate fingerprint")
            if args.action == "verify":
                record("verify", result=args.result, fingerprint=args.fingerprint)
            elif args.action == "complete":
                last = next((r for r in reversed(rows) if r["event"] in ("attempt", "verify")), {})
                if last.get("result") not in ("PASS", "NOT_APPLICABLE") or last.get("fingerprint") != args.fingerprint:
                    raise ValueError("record final verification of this candidate first")
                record("complete", fingerprint=args.fingerprint, full=args.full_coverage)
            elif args.action == "import-run":
                run_id = identifier(args.run_id)
                if any(r.get("run_id") == run_id for r in rows):
                    raise ValueError("already counted this run")
                counts, ok = read_usage(sys.stdin)
                record("usage", role=args.role, run_id=run_id, counts=counts, ok=ok,
                       model=args.model, effort=args.effort)
            elif args.action != "report":
                record(args.action)
            if args.action in ("report", "complete"):
                print(json.dumps(report(rows), indent=2))
    except (OSError, ValueError) as error:
        parser.error(str(error))


if __name__ == "__main__":
    main()
