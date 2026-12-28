# Browser idle expiry and session cache observations

[Evidence index](../../COMPATIBILITY.md)

Pinned Frappe 16.61.0 installs `tabSessions` from
`frappe/database/postgres/framework_postgres.sql`. The System Settings
DocType defines `session_expiry` as 170:00. On this installed site
`sessions.get_expiry_period` normalizes that setting to 170:00:00.
Its 240-hour fallback applies only if the setting is empty.
`auth.LoginManager.make_session` constructs `sessions.Session`.
Start writes a hashed sid to PostgreSQL and the site's Redis
`session` hash. Resume checks Redis first and reads the database on
a miss. CookieManager.init_cookies renews the sid. On successful
dispatch `app.sync_database` schedules Session.update after response.
The threshold comparison is strict. Expiry and logout use
`sessions.delete_session`, which commits deletion before eviction.

The two-site native HTTP probe issued a new Administrator cookie
and observed Max-Age 612000 on login and resume. With only that
fixture's timestamps adjusted, warm reads at 590 seconds kept
lastupdate unchanged and reads at 605 seconds advanced it. Evicting
a ten-second-old entry caused a refresh and refill. Both warm and
cold expired reads returned HTTP 401 SessionExpired and removed the
row and field. The other site rejected the cookie. Local capture
`.cache/reference/session-probe/observations.json` records HTTP status,
message, exception, Max-Age, sid equality, row presence, timestamp
change and cache presence for each resume.

A separate controlled probe logged out, observed 401, then restored
the pre-logout cache field to simulate a delayed refill. Native
get_logged_user returned HTTP 200 Administrator with no session row.
Evicting the field restored 401. This tested the stale state directly.
It did not measure the frequency of a concurrent race. Local evidence
is in `.cache/reference/session-probe/stale.json`.

Deliberate difference under the user's delegated choice. Emerald must
verify live PostgreSQL state even on a Redis hit. This costs a database
lookup but preserves logout and atomic User disable across stale refills.

Emerald keeps its existing PostgreSQL session table and explicit
expires_at column. The cache stores user, CSRF token and last_updated.
Lookup compares these against the live row. Redis therefore controls
refill timing and does not eliminate the PostgreSQL read. A successful
request updates the row only if its version is still current and the
session is live. Rotation, pruning and User revocation collect deleted
digests in the transaction and evict after commit. The existing
PostgreSQL-only mode uses the elapsed threshold. A configured but
unavailable cache behaves as a miss, which can increase database writes.
The default applies to managed browser sessions. Configurable System
Settings, impersonation deadlines and User activity metadata are outside
this comparison.

Emerald replay passed on fresh PostgreSQL databases with shared Redis.
Two loopback servers matched the native login, warm, other-site,
590-second, 605-second, cold and expired identity cases. The HTTP
probe also checked stable CSRF, successful resource refresh, rejected
CSRF without refresh, pruning, rotation, logout, rollback and disable.
Restoring a logged-out field produced 401 and eviction in Emerald.
The race detector passed for the session package and
TestUserLifecycleOracle, including competing login and disable.
Local replay script and output are in `.cache/session-refresh/check.sh`
and `.cache/session-refresh/replay.log`.
