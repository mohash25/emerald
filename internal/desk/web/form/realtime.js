import { showStatus } from "../workspace/shell.js";

import { openRealtime } from "../workspace/realtime.js";

// Subscribe to record updates and preserve unsaved changes when another session saves.
export async function watchRecord(record, hasChanges = () => false, isSaving = () => false) {
  const socket = await openRealtime();
  if (!socket) return;

  socket.on("connect", () => {
    socket.emit("doc_subscribe", record.doctype, record.name);
  });
  socket.on("doc_update", (event) => {
    if (event.doctype !== record.doctype || event.name !== record.name ||
        !event.modified || event.modified === record.modified || isSaving()) return;
    if (hasChanges()) {
      showStatus("This record changed in another session. Your unsaved changes are still here.", true);
    } else {
      socket.disconnect();
      location.reload();
    }
  });
  socket.connect();
}
