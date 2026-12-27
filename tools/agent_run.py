"""Run one explicitly approved Emerald implementation tier, without retries."""

import argparse
import subprocess
import sys
import tomllib
import uuid

if __package__:
    from .agent_usage import ROOT, TIERS, journal, read_usage
else:
    from agent_usage import ROOT, TIERS, journal, read_usage


def command(tier):
    """Select both settings explicitly since CLI defaults vary by model."""
    model, effort = TIERS[tier]
    return [
        "codex", "exec", "--ephemeral", "--strict-config", "--sandbox", "workspace-write",
        "--json", "--model", model, "-c", f'model_reasoning_effort="{effort}"', "-",
    ]


def run(feature, tier, brief):
    """Hold the checkout lock until the worker exits. Never store raw JSONL."""
    if not brief.strip():
        raise ValueError("supply the approved implementation brief on stdin")
    role = ROOT / ".codex/agents/atomic_implementer.toml"
    instructions = tomllib.loads(role.read_text())["developer_instructions"]
    model, effort = TIERS[tier]
    prompt = f"{instructions}\nApproved implementation tier {tier} ({model}, {effort}).\n{brief}"
    with journal(feature) as (_, record):
        run_id = uuid.uuid4().hex
        record("attempt", tier=tier, run_id=run_id, model=model, effort=effort)
        # Communicate via subprocess.run so a full stdout pipe cannot block stdin.
        worker = subprocess.run(command(tier), cwd=ROOT, input=prompt, stdout=subprocess.PIPE, text=True)
        counts, ok = read_usage(worker.stdout.splitlines(), show_result=True)
        code = worker.returncode
        record("usage", role="implementation", run_id=run_id, model=model,
               effort=effort, ok=ok and code == 0, counts=counts)
        if code or not ok:
            raise ValueError(f"implementation run failed or incomplete (exit {code}). Inspect before retrying.")


def main():
    """Require a human-authorized selection for every invocation."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("feature")
    parser.add_argument("--approved-tier", required=True, choices=TIERS,
                        help="specify only the exact tier authorized by the user")
    args = parser.parse_args()
    try:
        run(args.feature, args.approved_tier, sys.stdin.read())
    except (OSError, ValueError) as error:
        parser.error(str(error))


if __name__ == "__main__":
    main()
