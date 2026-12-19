const { createServer, STATUS_CODES } = require("node:http");
const { timingSafeEqual } = require("node:crypto");
const { Server } = require("socket.io");

const key = process.env.EMERALD_REALTIME_KEY || "";
const port = Number(process.env.EMERALD_REALTIME_PORT);
const sites = new Map(Object.entries(JSON.parse(process.env.EMERALD_REALTIME_SITES || "{}")).map(([site, target]) => {
  const url = new URL(target);
  if (url.protocol !== "http:" || url.hostname !== site || url.href !== url.origin + "/") {
    throw new Error("Each site must map to its Go HTTP origin");
  }
  return [site, url];
}));
if (key.length < 32 || !Number.isInteger(port) || port < 1 || port > 65535 || sites.size === 0) {
  throw new Error("Configure EMERALD_REALTIME_KEY, EMERALD_REALTIME_PORT and EMERALD_REALTIME_SITES");
}

function trusted(request) {
  const supplied = Buffer.from(request.headers["x-emerald-realtime-key"] || "");
  const expected = Buffer.from(key);
  return supplied.length === expected.length && timingSafeEqual(supplied, expected);
}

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

function readDocument(site, cookie, doctype, name) {
  return readSession(site, cookie, "/api/method/emerald.realtime.authorize?" + new URLSearchParams({ doctype, name }));
}

function docRoom(doctype, name) {
  return "doc:" + doctype + "/" + name;
}

function documentKey(doctype, name) {
  return typeof doctype === "string" && typeof name === "string" &&
    doctype.length > 0 && doctype.length <= 140 && !doctype.includes("/") &&
    name.length > 0 && name.length <= 140 && name !== "." && name !== "..";
}

function reply(response, status) {
  response.writeHead(status);
  response.end(STATUS_CODES[status] || "");
}

const namespaces = new Map();
const server = createServer(async (request, response) => {
  if (request.method !== "POST" || request.url !== "/publish") return reply(response, 404);
  if (!trusted(request)) return reply(response, 403);
  try {
    let body = "";
    for await (const chunk of request) {
      body += chunk;
      if (Buffer.byteLength(body) > 4096) return reply(response, 413);
    }
    const { site, doctype, name, modified } = JSON.parse(body);
    const namespace = namespaces.get(site);
    if (!namespace || !documentKey(doctype, name) || typeof modified !== "string") return reply(response, 400);
    const room = docRoom(doctype, name);
    const sockets = await namespace.in(room).fetchSockets();
    await Promise.all(sockets.map(async (subscriber) => {
      const allowed = await readDocument(site, subscriber.data.cookie, doctype, name);
      const socket = namespace.sockets.get(subscriber.id);
      if (!socket?.rooms.has(room)) return;
      if (!allowed) {
        await socket.leave(room);
        return;
      }
      socket.emit("doc_update", { doctype, name, modified });
    }));
    return reply(response, 202);
  } catch {
    return reply(response, 400);
  }
});

const io = new Server(server, {
  maxHttpBufferSize: 4096,
  allowRequest: (request, callback) => callback(null, trusted(request)),
});
io.of("/").use((_socket, next) => next(new Error("Select a site namespace")));
for (const [site, origin] of sites) {
  const namespace = io.of("/" + site);
  namespaces.set(site, namespace);
  namespace.use(async (socket, next) => {
    if (socket.request.headers.host !== origin.host) return next(new Error("Invalid site"));
    const cookie = socket.request.headers.cookie?.split(";").map((part) => part.trim())
      .find((part) => part.startsWith("sid="));
    const identity = await readSession(site, cookie, "/api/method/emerald.realtime.authorize");
    if (!identity?.message || identity.message === "Guest") return next(new Error("Sign in required"));
    socket.data.cookie = cookie;
    next();
  });
  namespace.on("connection", (socket) => {
    const pending = new Map();
    socket.on("doc_subscribe", async (doctype, name, ack) => {
      if (!documentKey(doctype, name)) return;
      const room = docRoom(doctype, name);
      const attempt = Symbol();
      pending.set(room, attempt);
      const grant = await readDocument(site, socket.data.cookie, doctype, name);
      if (pending.get(room) !== attempt) return;
      pending.delete(room);
      if (grant && socket.connected) await socket.join(room);
      if (typeof ack === "function") ack(grant ? { modified: grant.modified } : null);
    });
    socket.on("doc_unsubscribe", async (doctype, name) => {
      if (!documentKey(doctype, name)) return;
      const room = docRoom(doctype, name);
      pending.delete(room);
      await socket.leave(room);
    });
  });
}
server.listen(port, "127.0.0.1", () => console.log("Emerald realtime listening on 127.0.0.1:" + port));
