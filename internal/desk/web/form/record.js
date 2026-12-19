import { createRecord, loadFields, loadRecord } from "../api.js";
import { recordURL } from "../workspace/navigation.js";
import { element, runAction } from "../workspace/shell.js";
import { displayValue, fieldLabel, recordBody, renderControl } from "./controls.js";

export async function openForm(doctype, name) {
  element("record-page").hidden = false;
  element("doctype-title").textContent = doctype;
  element("lookup-doctype").value = doctype;
  element("lookup-name").value = name || "";
  element("new-record").href = recordURL(doctype, "", "new-record");
  element("new-record").hidden = !name;

  const fields = await loadFields(doctype);
  if (name) {
    const record = await loadRecord(doctype, name);
    showRecord(fields, record);
    return;
  }
  showCreate(doctype, fields);
}

function showCreate(doctype, fields) {
  const inputs = [];
  const container = element("fields");
  for (const field of fields) {
    // The demo actor writes level-zero fields. The server checks permissions
    // independently on all document writes.
    if (field.hidden || field.read_only || field.permlevel !== 0) continue;
    const input = renderControl(field, container);
    if (input) inputs.push({ field, input });
  }
  const form = element("document-form");
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    return runAction(form.querySelector("button[type=submit]"), async () => {
      const saved = await createRecord(doctype, recordBody(inputs));
      location.assign(recordURL(doctype, saved.name));
    });
  });
  form.hidden = false;
}

function showRecord(fields, record) {
  const list = element("document-values");
  for (const field of fields) {
    if (field.hidden || !Object.hasOwn(record, field.fieldname)) continue;
    const label = document.createElement("dt");
    const value = document.createElement("dd");
    label.textContent = fieldLabel(field);
    value.textContent = displayValue(field, record[field.fieldname]);
    list.append(label, value);
  }
  list.hidden = false;
}
