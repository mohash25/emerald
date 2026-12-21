const { createServer } = require("node:http");
const { timingSafeEqual } = require("node:crypto");
const { Server } = require("socket.io");
const { createClient } = require("redis");

const key = process.env.EMERALD_REALTIME_KEY || "";
const port = Number(process.env.EMERALD_REALTIME_PORT);
const redisURL = process.env.EMERALD_REALTIME_REDIS_URL;
const channel = process.env.EMERALD_REALTIME_CHANNEL || "emerald:realtime:events";
const sites = new Map(Object.entries(JSON.parse(process.env.EMERALD_REALTIME_SITES || "{}")).map(([site, target]) => {
  const url = new URL(target);
  if (url.protocol !== "http:" || url.hostname !== site || url.href !== url.origin + "/") {
    throw new Error("Each site must map to its Go HTTP origin");
  }
  return [site, url];
}));
if (key.length < 32 || !Number.isInteger(port) || port < 1 || port > 65535 || sites.size === 0 || !redisURL) {
  throw new Error("Configure EMERALD_REALTIME_KEY, EMERALD_REALTIME_PORT, EMERALD_REALTIME_SITES and EMERALD_REALTIME_REDIS_URL");
}

// Verify the secret header supplied by the Go loopback proxy.
function trusted(request) {
  const supplied = Buffer.from(request.headers["x-emerald-realtime-key"] || "");
  const expected = Buffer.from(key);
  return supplied.length === expected.length && timingSafeEqual(supplied, expected);
}

// Ask the selected site's Go server to validate the cookie and requested permissions.
async function readSession(site, cookie, path) {
  if (!cookie) return null;
  try {
    const response = await fetch(new URL(path, sites.get(site)), {
      headers: { Cookie: cookie, "X-Emerald-Realtime-Key": key },
      redirect: "error",
      signal: AbortSignal.timeout(2000),
    });
    if (!response.ok) {
      await response.body?.cancel();
      return null;
    }
    return await response.json();
  } catch {
    return null;
  }
}

// Recheck access to the named record and read its current modification timestamp.
function readDocument(site, cookie, doctype, name) {
  return readSession(site, cookie, "/api/method/emerald.realtime.authorize?" + new URLSearchParams({ doctype, name }));
}

// Authorize a list subscription or the delivery of one named list event.
function readList(site, cookie, doctype, name) {
  const query = new URLSearchParams({ doctype, list: "1" });
  if (name) query.set("name", name);
  return readSession(site, cookie, "/api/method/emerald.realtime.authorize?" + query);
}

// Form the Socket.IO room name for record list updates.
function doctypeRoom(doctype) {
  return "doctype:" + doctype;
}

// Form the Socket.IO room name for one named record.
function docRoom(doctype, name) {
  return "doc:" + doctype + "/" + name;
}

// Validate a subscription's DocType before building a room or authorization request.
function validDoctype(doctype) {
  return typeof doctype === "string" && doctype.length > 0 && doctype.length <= 140 && !doctype.includes("/");
}

// Validate the DocType and record name in a document subscription.
function documentKey(doctype, name) {
  return validDoctype(doctype) && typeof name === "string" &&
    name.length > 0 && name.length <= 140 && name !== "." && name !== "..";
}

const namespaces = new Map();
const server = createServer((_request, response) => {
  response.writeHead(404).end();
});

// Validate a Redis event and check current access before emitting it to eligible sockets.
async function deliver(payload) {
  const { event, namespace: site, room, owner, message } = JSON.parse(payload);
  const namespace = namespaces.get(site);
  if (!namespace || !message || !documentKey(message.doctype, message.name)) return;
  const { doctype, name, modified, user } = message;
  const list = event === "list_update";
  if (list) {
    if (typeof user !== "string" || room !== doctypeRoom(doctype)) return;
  } else if (event !== "doc_update" || typeof modified !== "string" || room !== docRoom(doctype, name)) {
    return;
  }

  const sockets = await namespace.in(room).fetchSockets();
  await Promise.all(sockets.map(async (subscriber) => {
    // Room membership may outlive a revoked session or permission. Ask Go
    // for the current decision before sending record details.
    const cookie = subscriber.data.cookie;
    const access = list ? await readList(site, cookie, doctype, name) : await readDocument(site, cookie, doctype, name);
    const socket = namespace.sockets.get(subscriber.id);
    if (!socket?.rooms.has(room)) return;
    if (!access) {
      await socket.leave(room);
      return;
    }
    if (list && (access.deliver === false || (access.owner_only && access.actor !== owner))) return;
    socket.emit(event, list ? { doctype, name, user } : { doctype, name, modified });
  }));
}

// Track pending subscriptions so a stale authorization result cannot undo a
// later unsubscribe or replace a newer attempt.
function roomMembership(socket) {
  const pending = new Map();

  return {
    // Join only if authorization succeeds and this attempt is still the latest for the room.
    async subscribe(room, authorize) {
      const attempt = Symbol();
      pending.set(room, attempt);
      const grant = await authorize();
      if (pending.get(room) !== attempt) return null;
      pending.delete(room);
      if (grant && socket.connected) await socket.join(room);
      return grant;
    },
    // Invalidate any pending subscription before leaving the room.
    async unsubscribe(room) {
      pending.delete(room);
      await socket.leave(room);
    },
  };
}

const io = new Server(server, {
  maxHttpBufferSize: 4096,
  allowRequest: (request, callback) => callback(null, trusted(request)),
});
io.of("/").use((_socket, next) => next(new Error("Select a site namespace")));
for (const [site, origin] of sites) {
  const namespace = io.of("/" + site);
  namespaces.set(site, namespace);
  namespace.use(async (socket, next) => {
    // Match the handshake to the configured origin before forwarding its
    // session cookie to the site's Go server.
    if (socket.request.headers.host !== origin.host) return next(new Error("Invalid site"));
    const cookie = socket.request.headers.cookie?.split(";").map((part) => part.trim())
      .find((part) => part.startsWith("sid="));
    const identity = await readSession(site, cookie, "/api/method/emerald.realtime.authorize");
    if (!identity?.message || identity.message === "Guest") return next(new Error("Sign in required"));
    socket.data.cookie = cookie;
    next();
  });
  namespace.on("connection", (socket) => {
    const membership = roomMembership(socket);
    socket.on("doc_subscribe", async (doctype, name, ack) => {
      if (!documentKey(doctype, name)) return;
      const grant = await membership.subscribe(docRoom(doctype, name),
        () => readDocument(site, socket.data.cookie, doctype, name));
      if (typeof ack === "function") ack(grant ? { modified: grant.modified } : null);
    });
    socket.on("doc_unsubscribe", async (doctype, name) => {
      if (documentKey(doctype, name)) await membership.unsubscribe(docRoom(doctype, name));
    });
    socket.on("doctype_subscribe", async (doctype, ack) => {
      if (!validDoctype(doctype)) return;
      const grant = await membership.subscribe(doctypeRoom(doctype),
        () => readList(site, socket.data.cookie, doctype));
      if (typeof ack === "function") ack(Boolean(grant));
    });
    socket.on("doctype_unsubscribe", async (doctype) => {
      if (validDoctype(doctype)) await membership.unsubscribe(doctypeRoom(doctype));
    });
  });
}
const subscriber = createClient({ url: redisURL });
subscriber.on("error", (error) => console.error("Realtime Redis:", error.code || error.name));

// Connect the Redis subscriber before accepting Socket.IO traffic.
async function start() {
  await subscriber.connect();
  await subscriber.subscribe(channel, (payload) => {
    deliver(payload).catch((error) => console.error("Realtime delivery:", error.name));
  });
  server.listen(port, "127.0.0.1", () => console.log("Emerald realtime listening on 127.0.0.1:" + port));
}

start().catch((error) => {
  console.error("Realtime startup:", error.code || error.name);
  process.exitCode = 1;
  if (subscriber.isOpen) subscriber.destroy();
});
