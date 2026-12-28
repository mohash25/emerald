# Measure completed features

[Workflow index](../AGENT_WORKFLOW.md)

## Feature measurements

Use a unique, non-sensitive feature ID. The standard-library tools require
Python 3.11+ and POSIX file locking. They keep only selected metadata in
the ignored `.cache/agent-usage/features.jsonl`. No raw CLI output or
brief is saved by these tools. A started implementation counts even if
the process fails. A verification pass is a coordinator verdict on one
candidate, including a failed or blocked verdict. Record it once.

```sh
python3 tools/agent_usage.py "$feature" verify PASS "$fingerprint"
python3 tools/agent_usage.py "$feature" report
python3 tools/agent_usage.py "$feature" complete "$fingerprint"
```

Use FAIL, BLOCKED or NOT_APPLICABLE as defined in [verification](verification.md). Record completion
only for the verified candidate. Use `abandon` for discontinued work.
Elapsed time runs from planning start to recorded completion, including
waits. Keep independent Git approval separate. These records never
authorize staging, commits, model changes or parity exceptions.

When attributable JSONL exists, import it before completion.

```sh
python3 tools/agent_usage.py "$feature" import-run coordinator "$run_id" \
  --model gpt-6.3-astra --effort medium < "$run_jsonl"
```

The other import roles are reviewer and git. Confirm
the actual model and effort. Import distinct, non-overlapping runs once,
never an entire shared conversation. Implementation attempts are automatic.
Use `complete ... --full-coverage` only when every run through completion
is accounted for. Otherwise totals remain partial. Unknown counters stay
null. Uncached input subtracts cached input. Total tokens add input and
output once. Reasoning and cached tokens are already included.

Compare completed features of similar complexity by attempts, verification
passes, elapsed time and measured usage. Include corrections and track
abandoned work separately. Review the first ten comparable features before
tuning tiers. Keep observed Plus allowance information separate from token
counts. Never infer subscription cost or savings from raw tokens.
