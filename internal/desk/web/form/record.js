import { createRecord, deleteRecord, loadForm, loadRecord, updateRecord } from "../api.js";
import { recordURL } from "../workspace/navigation.js";
import { element, runAction } from "../workspace/shell.js";
import { loadRecordInfo, showSharing } from "./share.js";
import { watchRecord } from "./realtime.js";
import { bindLinkSearch, showLink } from "./link.js";
import { editChildTable, showChildTable } from "./children.js";
import { canWriteField, changedInput, displayValue, fieldInput, fieldLabel, recordBody } from "./controls.js";
import { configureSystemSettings } from "./system_settings.js";

// Open a new draft, a saved document, or the editor for a writable draft.
export async function openForm(doctype, name, actor, editing = false, loaded = null) {
  element("record-page").hidden = false;
  element("doctype-title").textContent = doctype;
  element("lookup-doctype").value = doctype;
  element("lookup-name").value = name || "";
  element("new-record").href = recordURL(doctype, "", "new-record");

  const [form, ...children] = loaded || await loadForm(doctype);
  const fields = form.fields;
  const isSingle = Boolean(form.issingle);
  element("new-record").hidden = !name || isSingle;
  const writeLevels = form.emerald_write_permlevels || [];
  const childFields = new Map(children.map(child => [child.name, child.fields]));
  if (name) {
    const record = await loadRecord(doctype, name);
    const draft = record.docstatus?.rawJSON === "0";
    const info = draft && !isSingle ? await loadRecordInfo(doctype, record.name) : null;
    // A personal or Everyone share can enable the Edit action. The saved
    // document and field permissions are checked again on submission.
    const canEdit = draft && (!info || Boolean(info.permissions.write) ||
      info.shared.some(share => (share.everyone || share.user === actor) && share.write));
    if (editing && canEdit) {
      const cancel = element("cancel-edit");
      cancel.href = recordURL(doctype, name);
      cancel.hidden = false;
      showEditor(doctype, fields, childFields, writeLevels, record);
      return;
    }
    const edit = element("edit-record");
    edit.href = recordURL(doctype, name, "edit-record");
    edit.hidden = !canEdit;
    showRecord(fields, childFields, record);
    watchRecord(record);
    if (!isSingle && draft && childFields.size === 0 && (!info || info.permissions.delete)) bindDelete(doctype, record.name);
    if (!isSingle) showSharing(doctype, record.name, actor, info, canEdit);
    return;
  }
  showEditor(doctype, fields, childFields, writeLevels);
}

// Render the writable fields and submit through the create or update API.
function showEditor(doctype, fields, childFields, writeLevels, record) {
  const inputs = [];
  const tables = [];
  const container = element("fields");
  for (const field of fields) {
    if (field.fieldtype === "Table") {
      if (!canWriteField(field, writeLevels)) continue;
      // Table writes replace the collection. Editing a hidden collection as
      // though it were empty could remove rows the actor cannot see.
      if (record && !Object.hasOwn(record, field.fieldname)) continue;
      tables.push(editChildTable(container, field, childFields.get(field.options), record?.[field.fieldname] || [], writeLevels));
    } else {
      const editableField = doctype === "System Settings" && field.fieldname === "time_zone" ? { ...field, read_only: 0 } : field;
      const input = fieldInput(editableField, container, record, writeLevels);
      if (!input) continue;
      inputs.push(input);
      if (field.fieldtype === "Link") bindLinkSearch(doctype, field, input.input);
    }
  }
  if (doctype === "System Settings") configureSystemSettings(inputs, record);
  const form = element("document-form");
  const button = form.querySelector("button[type=submit]");
  if (record) {
    button.textContent = "Save changes";
    // Check parent controls and child tables before a live reload can replace them.
    const hasChanges = () => inputs.some(changedInput) || tables.some(table => table.changed());
    watchRecord(record, hasChanges, () => button.disabled);
  }
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    return runAction(button, async () => {
      const extra = tables.filter(table => !record || table.changed()).map(table => table.entry());
      const body = recordBody(inputs, record, extra);
      if (record) {
        await updateRecord(doctype, record.name, body);
        location.assign(recordURL(doctype, record.name));
        return;
      }
      const saved = await createRecord(doctype, body);
      location.assign(recordURL(doctype, saved.name));
    });
  });
  form.hidden = false;
}

// Render the values returned by the permission-filtered record read.
function showRecord(fields, childFields, record) {
  const list = element("document-values");
  for (const field of fields) {
    if (field.hidden || !Object.hasOwn(record, field.fieldname)) continue;
    const label = document.createElement("dt");
    const value = document.createElement("dd");
    label.textContent = fieldLabel(field);
    if (field.fieldtype === "Table") {
      showChildTable(value, childFields.get(field.options), record[field.fieldname]);
    } else if (field.fieldtype === "Link" && record[field.fieldname]) {
      showLink(value, field, record[field.fieldname]);
    } else {
      value.textContent = displayValue(field, record[field.fieldname]);
    }
    list.append(label, value);
  }
  list.hidden = false;
}


// Confirm a draft deletion and return to the DocType list after success.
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
