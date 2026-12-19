# Emerald realtime

The Node.js process manages Socket.IO connections and document rooms. The
Emerald site router proxies `/socket.io/` and serves the private authorization
callback. Go verifies sessions and record read permissions on subscription
and delivery. The resource update handler publishes only after the database
transaction commits. It publishes to Redis Pub/Sub, and each sidecar
forwards the event to authorized sockets in its matching site and room.

For a local installation, install the locked dependencies with `npm ci
--prefix realtime`. Start the process on the same host as Emerald and
configure both processes with these settings.

| Setting | Purpose |
| --- | --- |
| `EMERALD_REALTIME_PORT` | The sidecar's loopback port |
| `EMERALD_REALTIME_KEY` | The shared key for proxy and authorization requests, at least 32 bytes |
| `EMERALD_REALTIME_REDIS_URL` | The Redis endpoint for publishing and subscribing |
| `EMERALD_REALTIME_CHANNEL` | The deployment's shared channel, defaults to `emerald:realtime:events` |

The Node.js process also reads `EMERALD_REALTIME_SITES`, a JSON object mapping
site hostnames to their Emerald HTTP origins. For the local example, the
value is `{"127.0.0.1":"http://127.0.0.1:8080"}`. Run
`npm start --prefix realtime` and start the Emerald HTTP server with the
same port, key, Redis endpoint and channel. The example executable uses
those settings to configure `web.Site.Realtime`.

The browser uses its existing session cookie and site namespace. It
refreshes a clean form when a record changes and shows a conflict message
when the editor contains unsaved input. Each Emerald process may proxy its own local
sidecar. Processes in the same deployment use the same Redis channel to
deliver update events for the HTTP resource save path. During a Redis
outage, saves still commit. Reopening a record reads its latest value.
Desk refreshes an open form in response to `doc_update` events.
