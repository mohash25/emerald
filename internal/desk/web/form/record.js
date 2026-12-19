import { createRecord, deleteRecord, loadFields, loadRecord, updateRecord } from "../api.js";
import { recordURL } from "../workspace/navigation.js";
import { element, runAction } from "../workspace/shell.js";
import { watchRecord } from "./realtime.js";
import { displayValue, fieldLabel, recordBody, renderControl } from "./controls.js";

export async function openForm(doctype, name, editing = false) {
  element("record-page").hidden = false;
  element("doctype-title").textContent = doctype;
  element("lookup-doctype").value = doctype;
  element("lookup-name").value = name || "";
  element("new-record").href = recordURL(doctype, "", "new-record");
  element("new-record").hidden = !name;

  const fields = await loadFields(doctype);
  if (name) {
    const record = await loadRecord(doctype, name);
    if (editing) {
      const cancel = element("cancel-edit");
      cancel.href = recordURL(doctype, name);
      cancel.hidden = false;
      showEditor(doctype, fields, record);
      return;
    }
    const edit = element("edit-record");
    edit.href = recordURL(doctype, name, "edit-record");
    edit.hidden = false;
    showRecord(fields, record);
    watchRecord(record);
    if (record.docstatus?.rawJSON === "0") bindDelete(doctype, record.name);
    return;
  }
  showEditor(doctype, fields);
}

function showEditor(doctype, fields, record) {
  const inputs = [];
  const container = element("fields");
  for (const field of fields) {
    // The demo actor writes level-zero fields. The server checks permissions
    // independently on all document writes.
    if (field.hidden || field.read_only || field.mask || field.permlevel !== 0) continue;
    const input = renderControl(field, container);
    if (!input) continue;
    if (record && record[field.fieldname] != null) {
      const value = displayValue(field, record[field.fieldname]);
      if (input.type === "checkbox") input.checked = value === "Yes";
      else input.value = record[field.fieldname] === "" ? "" : value;
    }
    inputs.push({ field, input, initial: input.type === "checkbox" ? input.checked : input.value });
  }
  const form = element("document-form");
  const button = form.querySelector("button[type=submit]");
  if (record) {
    button.textContent = "Save changes";
    const hasChanges = () => inputs.some(({ input, initial }) =>
      (input.type === "checkbox" ? input.checked : input.value) !== initial);
    watchRecord(record, hasChanges, () => button.disabled);
  }
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    return runAction(button, async () => {
      if (record) {
        await updateRecord(doctype, record.name, recordBody(inputs, record));
        location.assign(recordURL(doctype, record.name));
        return;
      }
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


function bindDelete(doctype, name) {
  const button = element("delete-record");
  button.hidden = false;
  button.addEventListener("click", () => {
    if (!window.confirm("Permanently delete this record?")) return;
    return runAction(button, async () => {
      await deleteRecord(doctype, name);
      location.assign(recordURL(doctype));
    });
  });
}
