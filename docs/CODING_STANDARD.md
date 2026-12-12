# Coding and review standard — proposal

The user requires consistent conventions, useful explanatory comments and clear
architecture. These details remain a D0 proposal; no code work is authorized
until D0 and the milestone plan are approved.

## Go

Use gofmt, idiomatic Go naming and Go Code Review Comments as review baseline.
Use Effective Go for core idioms and the Go module layout guide for organization;
Effective Go is not a complete modern language guide.

Sources:
- https://go.dev/wiki/CodeReviewComments
- https://go.dev/doc/effective_go
- https://go.dev/doc/modules/layout

Use descriptive names, cohesive acyclic packages and small public surfaces.
Prefer concrete types until a real consumer needs an interface; define small
interfaces at consuming boundaries. Return contextual errors, preserve identity
where callers need it, handle errors explicitly, and propagate context
cancellation through request/database operations.

## Comments and architecture

Document exported declarations and package purpose. Comments should explain
behavior, constraints, lifecycle order, transaction ownership, compatibility
quirks and non-obvious decisions. Link pinned upstream paths for surprising
behavior. Keep comments current; do not narrate obvious code. Use doc.go when
useful and examples for unclear public APIs.

A modular monolith is proposed, not approved. Keep domain behavior independent
of HTTP and specific clients; compose at executable boundaries. Avoid global
mutable request/site state, cycles, generic utility dumping grounds, premature
microservices and empty layers. Record consequential decisions briefly.

Keep transaction ownership and tenant boundaries explicit. Parameterize SQL;
validate and quote dynamic identifiers. Use exact decimal representations where
precision requires them. Do not hide permission/data-access differences behind
generic CRUD helpers.

## Verification and dependencies

Once Go exists, formatting changed Go files and running go test ./... and
go vet ./... are REQUIRED baseline checks. Add targeted PostgreSQL integration
tests for constraints, migrations, transactions and isolation; differential
tests for behavior; and race checks for concurrency changes as applicable.
Record failures/skips honestly. Idiom/style recommendations and architecture
rules above remain proposals until D0 approval. Pin toolchain, clients and service
versions through D0. No dependency is selected by this proposal. Preserve Frappe
patches.txt/model-sync migration behavior.

## Review

One purpose per commit with necessary tests/docs and readable explanation.
Future commits require explicit approval for each exact candidate after evidence
is presented. The initial bootstrap commit has separate one-time user
authorization, conditional on final checks and review.
