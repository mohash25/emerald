# Handoff

## Current state

Gate 1 remains active. Managed sites now support [System Settings in
Desk](compatibility/desk/system-settings.md#single-saves-and-system-settings-in-desk), including
permission checks, validation and stale edit detection. Scalar Singles
support reads and saves. List, create and delete remain unavailable.
The [login attempt limit](compatibility/auth/login-attempts.md#site-login-attempt-limit) now
applies to managed logins with Redis tracking enabled.

Next is [Step 3b, retry delay only](gates/01-identity-and-authorization.md#gate-1-system-settings-and-authentication-policies).
Hold the limit fixed. Compare retry timing against the native oracle
using the [default lockout evidence](compatibility/auth/login.md).

Step 3a passed verification and was committed as `7c38eb2`.
Preserve PostgreSQL session revocation on cache hits. Keep this slice
separate from settings caching, password policies and session expiry.

[Workflow](AGENT_WORKFLOW.md) · [Earlier handoffs](archive/status-history.md)
