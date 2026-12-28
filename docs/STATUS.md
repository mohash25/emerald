# Handoff

## Current state

Gate 1 remains active. Managed sites now support [System Settings in
Desk](compatibility/desk/system-settings.md#single-saves-and-system-settings-in-desk), including
permission checks, validation and stale edit detection. Scalar Singles
support reads and saves. List, create and delete remain unavailable.

The [attempt limit and retry delay](compatibility/auth/login-attempts.md)
now apply to managed logins with Redis tracking. Step 3b matched the
native retry window and isolated counters across two sites.

Next is [Step 3c, settings cache consistency](gates/01-identity-and-authorization.md#gate-1-system-settings-and-authentication-policies).
Trace request reuse, cross-worker invalidation and rollback before
implementation. Keep the login tracker on its direct document read.
Preserve PostgreSQL session revocation on cache hits. Password policy
and session expiry remain separate slices.

[Workflow](AGENT_WORKFLOW.md) · [Earlier handoffs](archive/status-history.md)
