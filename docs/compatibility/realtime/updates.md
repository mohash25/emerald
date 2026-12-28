# Realtime document updates

[Evidence index](../../COMPATIBILITY.md)

An isolated Frappe v16.61.0 probe invoked the document's update notifier on
two sites with the same fixture record name. The Redis `events` channel
received no notification before commit and none after rollback. Commit
published `doc_update` to `doc:Reference Probe/shared`, with the matching
site namespace and the `doctype`, `name`, and `modified` payload keys.
It also published a separate `list_update` event.

This verifies native publication timing and message shape. Socket.IO
interoperability and browser delivery are acceptance checks in the first
realtime slice.

## Node.js Socket.IO transport evaluation

A disposable Node.js v24.20.0 server and client, both pinned to Socket.IO
4.8.4, passed connections over WebSocket and HTTP polling. The test delivered
`doc_update` to subscribers in the same site namespace, kept an identically
named room in another namespace separate, and covered denied subscriptions,
unsubscribe, revocation and reconnect. Session and read decisions came from
fixture callbacks. Emerald's Go session integration, publish path and Desk
behavior remain integration checks.

## Emerald realtime integration

The Node.js sidecar and framework Go routes passed an integration run with
real PostgreSQL sessions on two localhost sites. WebSocket and polling
clients subscribed to identically named records in separate site
namespaces. Updates went only to the matching site. An unauthorized
record subscription, a cross-site namespace choice, and an unauthenticated
handshake were denied. A rejected save produced no event. Unsubscribe and
reconnect passed. Revoking record access or the session stopped delivery.

In Chrome, saving in one Desk tab refreshed a clean tab on the same record.
When the second tab contained unsaved input, it preserved that input and
showed a conflict message. The first integration run used one sidecar.

## Redis delivery across sidecars

Emerald published `doc_update` to Redis after the database commit using
the same event, namespace, room and message shape as the pinned Frappe
probe. A live integration run used two independent Socket.IO sidecars
and two site databases. An update reached both sidecars on the matching
site. The same record name on the other site received no event. A revoked
session and a rejected save also received no event.

In Chrome, a tab connected through a different sidecar refreshed after
a save. A dirty tab retained its input and showed a conflict. After
Redis was stopped, the API still committed a save and reopened the
updated record. Pub/Sub does not replay missed notifications.

The browser regression check captured a real `doc_update` WebSocket frame
on a background tab connected to the other sidecar. It covered both a
clean form reload and preservation of unsaved input. Desk subscribes on
connection and responds to pushed updates. It uses the pinned Frappe
client's credential and reconnect settings for this flow.

## Realtime list updates

Pinned Frappe emitted `list_update` after create, save and delete, and
emitted nothing after rollback. The Redis envelope used the site
namespace, the `doctype:<name>` room and the `doctype`, `name`, and `user`
message fields. Emerald matched the browser event for all three
operations with the fixture names and actor mapped across runtimes.

Emerald reuses its list policy when a socket joins the DocType room
and before delivery. For owner-only access, private routing data lets
the sidecar omit events about another owner's record, including when
a record was deleted. The owner value remains inside the Redis envelope.
The list refreshes its current page through the standard list API.

Chrome received a pushed event from a different sidecar and refreshed
the open list in place. The integration check also verified suppression
for other sites, unauthorized owners, revoked sessions and failed saves.
