import { listRecords, loadForm } from "../api.js";
import { fieldLabel } from "../form/controls.js";
import { recordURL } from "../workspace/navigation.js";
import { openRealtime } from "../workspace/realtime.js";
import { element, showError } from "../workspace/shell.js";

const pageSize = 20;

// Build the Desk route for a DocType and list offset.
function pageURL(doctype, start) {
  return "/desk?" + new URLSearchParams({ doctype, start });
}

// Open the selected DocType's list using its form metadata and configured sort.
export async function openList(doctype, offset, loaded = null) {
  element("list-page").hidden = false;
  element("list-title").textContent = doctype;
  element("list-create").href = recordURL(doctype, "", "new-record");
  const start = Number.isSafeInteger(offset) && offset >= 0 ? offset : 0;
  const [form] = loaded || await loadForm(doctype);
  const titleFields = form.fields.filter(field => !field.hidden && !field.mask && field.permlevel === 0);
  const title = titleFields.find(field => field.fieldname === form.title_field && field.fieldtype === "Data") ||
    titleFields.find(field => field.fieldtype === "Data");
  const columns = title ? ["name", title.fieldname] : ["name"];
  const sortField = form.sort_field || "creation";
  const order = sortField.includes(",") ? sortField : sortField + " " + (form.sort_order || "desc");
  // Refetch the current page with the same columns, offset, and order.
  const refresh = () => refreshPage(doctype, title, columns, start, order);
  await refresh();
  watchList(doctype, refresh);
}

// Subscribe to list updates and coalesce refreshes while a request is in flight.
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

// Replace the visible list rows and update pagination from the returned page.
async function refreshPage(doctype, title, columns, start, order) {
  const rows = await listRecords(doctype, columns, start, pageSize + 1, order);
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
