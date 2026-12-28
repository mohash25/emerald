# Gate 0. Baseline and coverage

[Roadmap](../PLAN.md) · [Current handoff](../STATUS.md)

Reuse M1–M3 oracle, raw metadata and document evidence. Map upstream tests to capabilities, including authentication, public v1 and v2 APIs, and site boundaries. Add reusable fixtures and keep a compatibility ledger.

## End-to-end acceptance

Replay the existing scenarios from a clean fixture. A deliberate difference fails the comparison and reports its scenario and contract.

The initial source inventory found 332 DocType definitions and 409
upstream test modules at the pin. These are discovery inputs, not a
count of all public behavior or a claim of coverage. Existing coverage maps
from COMPATIBILITY.md and recorded captures. Add the public API and CLI
surfaces, browser workflows, events, app hooks and side effects as named
contracts. Each contract maps to a source entry point, release gate, scenario
and evidence. Give uncovered cases an explicit status.
