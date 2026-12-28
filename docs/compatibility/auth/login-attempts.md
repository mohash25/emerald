# Site login attempt limit

[Evidence index](../../COMPATIBILITY.md)

**Architecture.** The Core System Settings Int field defaults to 10.
In pinned `auth.py`, `LoginManager.authenticate` and
`get_login_attempt_tracker` use a direct Single read. Emerald's login
manager reads the same field through `document.GetDocInTransaction` on
the bound database when tracking is configured. The existing atomic Redis
script checks whether either prior count strictly exceeds a positive limit.
Frappe's `SystemSettings.set_defaults` reaches `defaults._clear_cache`
and `cache_manager.clear_cache`. For this setting Emerald clears the two
affected site hashes after a committed limit change. This check covers
limit changes with reachable Redis and a fixed 60-second window.

**Native and Emerald replay.** With a limit of 1, the first two failures
returned 401 AuthenticationError and the third returned 500 SecurityException.
On the second site the default allowed eleven failures before blocking.
Zero continued counting without blocking. The native counters disappeared
on a limit change. Emerald matched these sequences, including re-enabling
the limit. The two-site PostgreSQL and Redis replay also verified account
blocking across addresses, rollback preserving a lock and a limit change
leaving the other site's lock intact. Local captures are
`.cache/reference/settings-probe/{limit,counts}.json` and
`.cache/login-limit/replay.log`.

## Retry delay

**Source.** With a positive limit, `auth.get_login_attempt_tracker` uses
the System Settings Int `allow_login_after_fail` (default 60 seconds).
`LoginAttemptTracker.add_failure_attempt` and `is_user_allowed` measure
from the first failure. The window ends at equality. With a nonpositive
limit, the tracker uses its 300-second counting default without blocking.
Emerald passes both fields from one Single read to the existing Redis
script. A committed change to either setting clears both site hashes.

**Comparison.** With the limit fixed at 1, both runtimes returned two
401 AuthenticationErrors followed by a 500 SecurityException for windows
of 60 and 12 seconds. After 12.25 seconds another failed login returned
401. Delays of 0 and −1 each gave three 401 responses. Emerald also
retained the second site's longer lock and preserved counters on rejected
and unchanged saves. Local captures are
`.cache/reference/settings-probe/delay.json` and `.cache/login-delay/{http,tracker}.log`.
