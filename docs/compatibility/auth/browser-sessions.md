# Desk browser sessions

[Evidence index](../../COMPATIBILITY.md)

The loopback demo accepts Frappe-shaped login and logout requests and the
logged-user method. It creates expiring host-only `sid` cookies and
persists their hashed identifiers, actors, CSRF state and expiry in the
site's PostgreSQL session table. Cookie writes require a matching
`X-Frappe-CSRF-Token`. Emerald Desk reads the token from the authenticated
identity response when it starts or resumes a session.
Bearer access follows the existing route. The cookie is HttpOnly, and
the demo rejects cross-origin browser logins.

The native comparison used an isolated clone of the pinned Frappe site.
It matched supported login and logout response properties, HttpOnly and
Path attributes, authentication failure, authenticated identity, the
missing-CSRF error and rejection of a replayed cookie after logout.
The oracle obtains its token from the session API used by Desk boot.
User identities, random tokens, expiry times, and extra cookies and
error fields are outside the comparison. The compiled demo reused the same
cookie and CSRF token across two processes and a restart. It also verified
that logout in one process invalidates the cookie in another.

Pinned Frappe persists sessions in PostgreSQL and caches active sessions in
Redis. The original slice used fixed expiry in PostgreSQL. For the
managed site’s current behavior see [browser idle expiry](sessions.md#browser-idle-expiry-and-session-cache-observations). Set `EMERALD_M3_DEMO_DSN` to a fresh database
and `EMERALD_M5_SESSION_OBSERVATIONS` to the saved JSON to replay the native
comparison with `go test -v ./cmd/emerald-demo`. The storage checks use
`EMERALD_M5_SESSION_DSN` and `EMERALD_M5_OTHER_SESSION_DSN` for two
disposable PostgreSQL databases.
