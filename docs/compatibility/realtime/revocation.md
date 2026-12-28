# Realtime delivery after role revocation

[Evidence index](../../COMPATIBILITY.md)

Frappe's `realtime/handlers.js` asks `frappe.realtime.has_permission`
before joining a document or DocType room. The Redis subscriber in
`realtime/index.js` emits to that room using its existing membership.
Emerald's `realtime/server.cjs` also requests a current decision from
the selected site's Go backend at delivery, as approved in the
[first realtime slice](../../archive/milestones.md#first-realtime-slice).

The pinned native Socket.IO probe subscribed a reader to both rooms,
then removed the only role granting Read. The permission endpoint
returned HTTP 403 after commit. A subsequent save still sent
`doc_update` and `list_update` to the existing socket.

The Emerald replay used a fresh PostgreSQL site and separate Redis
connections for the permission cache and realtime. The reader and
administrator both received the two events before revocation. After
revocation, the reader's record request returned HTTP 403 and the
same connected socket received neither event. The administrator
received both events from the same save. This verifies the approved
delivery-time check with the cache enabled.

Local probe logs are in `.cache/reference/realtime-probe/native.log`
and `.cache/realtime-role-revocation-emerald.log`.
