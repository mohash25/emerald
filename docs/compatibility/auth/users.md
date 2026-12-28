# Managed users and revocation

[Evidence index](../../COMPATIBILITY.md)

## Native User lifecycle and session revocation

The source trace follows `frappe/model/sync.py` for Core User and
Has Role definitions and `frappe/installer.py` for internal `__Auth`
installation. The normal save entry points are `frappe/api/v1.py` and
`frappe/desk/form/save.py`. They hand the write to `model/document.py`
and `core/doctype/user/user.py`. The User controller owns email
naming, role cleanup, password handoff, and disabling. System Manager
grants are DocPerm rows and the User controller protects standard
users. Login uses `auth.py`, User credential lookup, and
`utils/password.py`. The browser cookie resumes through `sessions.py`.

The isolated native replay created an enabled System User, normalized
the email to lowercase, removed a duplicate role, and returned no
initial password. PostgreSQL held a salted PBKDF2 hash in `__Auth`.
Two distinct sessions could read a protected record using the assigned
role. An ordinary user could not edit Administrator. A System Manager
could disable the fixture User and could not read Administrator.
Administrator could not be disabled even from the administrator session.

After disabling the User, both session rows on the affected site were
deleted. A replayed cookie returned HTTP 401 `SessionExpired` on the
identity method and HTTP 403 `PermissionError` on the protected
resource. A fresh login returned HTTP 401 `AuthenticationError`.
On the other site, the same identity retained its session and record
access. Re-enabling allowed a fresh login while the old cookie still
failed.

A second disable request set the mandatory first name to an empty value.
The save returned HTTP 417 `MandatoryError` and the stored User
remained enabled. The previously valid session was deleted. In the
source, `User.check_enable_disable` calls `LoginManager.logout`
during controller validation. `sessions.delete_session` commits the
deletion before the document save reaches mandatory-field validation.
The [Gate 1 plan](../../archive/milestones.md#gate-1-site-managed-users-and-session-revocation)
records the approved difference for this failed-save behavior.

The native capture is
`.cache/reference/user-lifecycle-probe/observations-extended.json`.

## Emerald managed User and session revocation

Ordinary User resource writes and Desk saves use the document
creator and updater. The Core User controller supplies email naming
and normalizes the roles. The site bootstrap installs `__Auth`, and
the auth boundary verifies credentials before issuing a session
while holding the same User row lock as disable. A successful disable
deletes sessions in the User write transaction. A failed mandatory
field check preserves the stored User and its open sessions.

The managed loopback demo uses a stored Administrator credential
and the regular User and role models. The earlier two-account fixture
mode remains available for existing smoke tests. The bounded User
slice covers initial credentials for Desk users. See the next section
for default password scoring and login tracking. Website-user sign-in,
password resets, and the remaining session policies are open.

Chrome created a User through the standard Desk form, signed in with
its assigned role, and disabled the User through the same form. Normal
record and login requests were denied after disable. An already-connected
Socket.IO reader received no subsequent document/list event, and an
authorized control socket received both events from the same save.

The two-site HTTP replay passed with PostgreSQL, Redis permission caching,
and the Go race detector. It verified manager and reserved-user rules,
the PBKDF2 storage shape, role replacement with a warm cache, failed-save
rollback, login racing with disable, re-enable, and isolation between sites.
The separate permission cache, role, field, User Permission, and sharing
regression replays passed.

Local replay logs are in `.cache/user-lifecycle-checks.log`,
`.cache/user-lifecycle-permission-regressions.log`, and
`.cache/user-lifecycle-browser.log`.
