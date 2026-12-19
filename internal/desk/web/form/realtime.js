import { showStatus } from "../workspace/shell.js";

async function socketClient() {
  if (globalThis.io) return globalThis.io;
  await new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = "/socket.io/socket.io.js";
    script.onload = resolve;
    script.onerror = reject;
    document.head.append(script);
  });
  return globalThis.io;
}

export async function watchRecord(record, hasChanges = () => false, isSaving = () => false) {
  let socket;
  try {
    const response = await fetch("/api/method/emerald.desk.realtime_site");
    if (!response.ok) return;
    const { message: site } = await response.json();
    const io = await socketClient();
    socket = io("/" + site, { autoConnect: false });
  } catch {
    return;
  }

  function refresh(modified) {
    if (!modified || modified === record.modified || isSaving()) return;
    if (hasChanges()) {
      showStatus("This record changed in another session. Your unsaved changes are still here.", true);
    } else {
      socket.disconnect();
      location.reload();
    }
  }

  socket.on("connect", () => {
    socket.emit("doc_subscribe", record.doctype, record.name, (grant) => refresh(grant?.modified));
  });
  socket.on("doc_update", (event) => {
    if (event.doctype === record.doctype && event.name === record.name) refresh(event.modified);
  });
  window.addEventListener("pagehide", () => socket.disconnect(), { once: true });
  socket.connect();
}
