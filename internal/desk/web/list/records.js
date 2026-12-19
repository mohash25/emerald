import { listRecords, loadFields } from "../api.js";
import { fieldLabel } from "../form/controls.js";
import { recordURL } from "../workspace/navigation.js";
import { element } from "../workspace/shell.js";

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
  const rows = await listRecords(doctype, title ? ["name", title.fieldname] : ["name"], start, pageSize + 1);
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
    element("list-records").append(item);
  }
  element("list-empty").hidden = rows.length !== 0;
  element("list-results").hidden = rows.length === 0;
  const previous = element("list-previous");
  previous.hidden = start === 0;
  previous.href = pageURL(doctype, Math.max(0, start - pageSize));
  const next = element("list-next");
  next.hidden = rows.length <= pageSize;
  next.href = pageURL(doctype, start + pageSize);
}
