# Native permission cache observations

[Evidence index](../../COMPATIBILITY.md)

Frappe initializes its cache through `setup_redis_cache_connection` in
`frappe/__init__.py` and `setup_cache` in `frappe/utils/redis_wrapper.py`. The wrapper prefixes
hash keys with the site's database name and checks the request-local
copy before Redis. `get_roles` and `get_user_permissions` load the
`roles` and `user_permissions` hashes. Effective role permissions
are memoized in `frappe.local.role_permissions`. The realtime subscriber
uses the separate `redis_queue` setting.

Two independent pinned Frappe processes observed the same warm Redis
entries. Two sites with the same fixture user had separate hash keys.
Saving a User Permission evicted that user's restriction entry. Saving
a User with changed role membership evicted both of that user's entries.
Under sequential access, the next process saw the updated permission
or role. A rolled-back User Permission edit left the committed access
decision in effect.

In the controlled concurrent case, the eviction took place before the
writer committed. A second process filled Redis using the old committed
rows, and a third process still saw the old Write grant after the commit.
Clearing only the fixture's two entries restored the database decision.
The [permission cache plan](../../archive/milestones.md#permission-cache-infrastructure)
records the approved difference. Emerald commits changed permission
inputs and their revisions together, and then evicts Redis fields.
The authorization query compares a cached revision with the same
PostgreSQL snapshot it uses to read the inputs on a miss. Effective
DocPerm, ownership, and named shares are evaluated from the site database.

The PostgreSQL and Redis replay passed on two fresh sites with the race
detector. It exercised cold and warm reads, targeted eviction, rollback,
an unavailable Redis client, and the controlled stale refill. The stale
Write grant was denied after commit with both stale hashes still present
at the start of the check. The other site kept its original decision.
The User Permission HTTP replay also passed with the cache enabled.
Core permission model, role, write, field-level and sharing replays passed.

The native capture is in `.cache/permission-cache-native-observations.json`.
The Emerald replay log is in `.cache/permission-cache-checks.log`.
