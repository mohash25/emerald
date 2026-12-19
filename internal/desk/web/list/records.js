import { listRecords, loadFields } from "../api.js";
import { fieldLabel } from "../form/controls.js";
import { recordURL } from "../workspace/navigation.js";
import { openRealtime } from "../workspace/realtime.js";
import { element, showError } from "../workspace/shell.js";

const pageSize = 20;

function pageURL(doctype, start) {
  return "/desk?" + new URLSearchParams({ doctype, start });
}

export async function openList(doctype, offset) {
  element("list-page").hidden = false;
  element("list-title").textContent = doctype;
  element("list-create").href = recordURL(doctype, "", "new-record");
  const start = Number.isSafeInteger(offset) && offset >= 0 ? offset : 0;
  const fields = await loadFields(doctype);
  const title = fields.find(field => !field.hidden && !field.mask && field.fieldtype === "Data" && field.permlevel === 0);
  const columns = title ? ["name", title.fieldname] : ["name"];
  await refreshPage(doctype, title, columns, start);
  watchList(doctype, () => refreshPage(doctype, title, columns, start));
}

async function watchList(doctype, refresh) {
  const socket = await openRealtime();
  if (!socket) return;
  let pending = false;
  let refreshing = false;
  socket.on("connect", () => socket.emit("doctype_subscribe", doctype));
  socket.on("list_update", async (event) => {
    if (event?.doctype !== doctype) return;
    pending = true;
    if (refreshing) return;
    refreshing = true;
    try {
      while (pending) {
        pending = false;
        await refresh();
      }
    } catch (error) {
      showError(error);
    } finally {
      refreshing = false;
    }
  });
  socket.connect();
}

async function refreshPage(doctype, title, columns, start) {
  const rows = await listRecords(doctype, columns, start, pageSize + 1);
  const entries = document.createDocumentFragment();
  element("list-subject").textContent = title ? fieldLabel(title) : "Record ID";
  element("list-id").hidden = !title;
  for (const row of rows.slice(0, pageSize)) {
    const item = document.createElement("tr");
    const subject = document.createElement("td");
    const link = document.createElement("a");
    link.href = recordURL(doctype, row.name);
    link.textContent = (title && row[title.fieldname]) || row.name;
    subject.append(link);
    item.append(subject);
    if (title) {
      const id = document.createElement("td");
      id.textContent = row.name;
      item.append(id);
    }
    entries.append(item);
  }
  element("list-records").replaceChildren(entries);
  element("list-empty").hidden = rows.length !== 0;
  element("list-results").hidden = rows.length === 0;
  const previous = element("list-previous");
  previous.hidden = start === 0;
  previous.href = pageURL(doctype, Math.max(0, start - pageSize));
  const next = element("list-next");
  next.hidden = rows.length <= pageSize;
  next.href = pageURL(doctype, start + pageSize);
}
