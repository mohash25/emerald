# Default password policy and Redis login lockout

[Evidence index](../../COMPATIBILITY.md)

Frappe's User controller checks the initial password before saving the
User. `frappe/utils/password_strength.py` wraps zxcvbn with identity
context and a 128-character scoring cap. System Settings defaults to a
minimum score of 2. The native HTTP probe rejected a weak password with
HTTP 417 `ValidationError`, left the User absent, and accepted a strong
password.

The login manager owns the failed-attempt decision. The pinned defaults
permit eleven authentication failures, then reject the next request
within 60 seconds of the first failure with HTTP 500 `SecurityException`.
The native probe checked the account and the source address independently.
The same account and address could log in on a second site. Correct
credentials worked again after the original window expired.
The native capture is `.cache/reference/login-policy-probe/observations.json`.

Emerald keeps password validation on the User controller and uses the
Go zxcvbn scorer v1.0.1. Seven synthetic acceptance cases matched the
native scorer, covering common, short, and identity-derived credentials
as well as phrases and Unicode. Desk uses a generic password-requirement
message. The native scoring corpus and localized or pattern-specific
feedback remain outside this comparison.

Emerald's login manager uses site-prefixed Redis hashes
`login_failed_count` and `login_failed_time` on its cache connection.
It evaluates and updates the address and account together in an atomic
Redis script. The managed loopback server uses the connection address.
This slice covers the default settings with a reachable Redis cache.
The Redis-free demo and cache-unavailability behavior follow Emerald's
existing fallback. System Settings administration remains open.

The Emerald HTTP replay passed on two fresh PostgreSQL databases sharing
one Redis server. Weak initial passwords left both the User and credential
tables free of fixture rows. The replay matched the native failure count,
HTTP exception, lockout expiry, and site isolation. Unrelated accounts
and addresses on the same site could still sign in. Chrome passed the
weak-password message and the managed User lifecycle. The Redis tracker
transition test passed with the Go race detector.

Local Emerald evidence is in `.cache/login-lockout/emerald-checks.log`
and `.cache/login-lockout/desk-checks.log`.
