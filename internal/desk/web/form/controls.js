// The form and DocType editor share one list of supported controls.
const controls = new Map(Object.entries({
  Data: { tag: "input" },
  Link: { tag: "input" },
  Text: { tag: "textarea" },
  "Small Text": { tag: "textarea" },
  "Long Text": { tag: "textarea" },
  Select: { tag: "select" },
  Date: { tag: "input", type: "date" },
  Check: { tag: "input", type: "checkbox" },
  Int: { tag: "input", inputMode: "numeric" },
  Currency: { tag: "input", inputMode: "decimal" },
  JSON: { tag: "textarea" },
}));

export const fieldTypes = [...controls.keys()];

// The metadata API escapes labels and descriptions. Decode those entities,
// then assign them as text so they cannot introduce markup.
function metadataText(value) {
  const entities = { "&amp;": "&", "&lt;": "<", "&gt;": ">", "&#34;": '"', "&#39;": "'" };
  return value.replace(/&(?:amp|lt|gt|#34|#39);/g, (entity) => entities[entity]);
}

// Return the display label with the field name as a fallback.
export function fieldLabel(field) {
  return metadataText(field.label || field.fieldname);
}

// Create the input control that matches the field metadata.
export function renderControl(field, container) {
  const control = field.fieldtype === "Password" ? { tag: "input", type: "password" } : controls.get(field.fieldtype);
  if (!control) return null;
  const input = document.createElement(control.tag);
  if (control.type) input.type = control.type;
  if (field.fieldtype === "Password") input.autocomplete = "new-password";
  if (control.inputMode) input.inputMode = control.inputMode;
  if (control.tag === "textarea") input.rows = 3;
  if (control.tag === "select") {
    for (const option of (field.options || "").split("\n")) {
      input.add(new Option(option, option));
    }
  }
  input.name = field.fieldname;
  input.required = Boolean(field.reqd) && input.type !== "checkbox";
  const label = document.createElement("label");
  if (input.type === "checkbox") {
    label.className = "check";
    label.append(input, fieldLabel(field));
  } else {
    label.append(fieldLabel(field), input);
  }
  if (field.description) {
    const help = document.createElement("small");
    help.textContent = metadataText(field.description);
    label.append(help);
  }
  container.append(label);
  return input;
}

// Check the field's metadata and the actor's writable permission levels.
export function canWriteField(field, writeLevels) {
  return !field.hidden && !field.read_only && !field.mask &&
    (field.permlevel === 0 || writeLevels.includes(field.permlevel));
}

// Render an editable field and record its starting value for change tracking.
export function fieldInput(field, container, record, writeLevels) {
  const editable = canWriteField(field, writeLevels) && !(record && field.set_only_once);
  const stored = record?.[field.fieldname];
  if (!editable && (field.hidden || field.mask || !field.permlevel || stored == null)) return null;
  const input = renderControl(field, container);
  if (!input) return null;
  if (stored != null) {
    if (input.type === "checkbox") input.checked = displayValue(field, stored) === "Yes";
    else input.value = stored === "" ? "" : displayValue(field, stored);
  }
  if (!record && input.type === "checkbox") input.checked = String(field.default) === "1";
  if (!editable) {
    input.disabled = true;
    return null;
  }
  // An unreadable saved value can stay blank in an edit form. The server
  // retains it unless the user explicitly enters a replacement.
  if (record && field.permlevel > 0 && stored == null) input.required = false;
  return { field, input, initial: inputValue(input) };
}

// Convert a browser input value to the representation expected by the document API.
function inputValue(input) {
  return input.type === "checkbox" ? input.checked : input.value;
}

// Check whether the input differs from the value shown when the editor opened.
export function changedInput({ input, initial }) {
  return inputValue(input) !== initial;
}

// Build the create or update payload from the editable controls and child data.
export function recordBody(inputs, record, extra = []) {
  const parts = [...extra];
  if (record?.modified) parts.push('"modified":' + JSON.stringify(record.modified));
  for (const { field, input, initial } of inputs) {
    const valueNow = inputValue(input);
    if (record && valueNow === initial) continue;
    if (!record && input.value === "" && !input.required && field.fieldtype !== "Select") continue;
    // Leave decimal and integer values as text for Go's exact parser.
    // JSON controls keep the original literal after a syntax check.
    let value = JSON.stringify(valueNow);
    if (record && input.value === "" && ["JSON", "Currency", "Int"].includes(field.fieldtype)) {
      value = "null";
    } else if (field.fieldtype === "JSON") {
      try {
        JSON.parse(input.value);
      } catch {
        input.focus();
        throw new Error(fieldLabel(field) + " must contain valid JSON.");
      }
      value = input.value;
    }
    parts.push(JSON.stringify(input.name) + ":" + value);
  }
  return "{" + parts.join(",") + "}";
}

// Format a stored value for the read-only form.
export function displayValue(field, value) {
  if (value == null || value === "") return "—";
  if (field.fieldtype === "Check") return value.rawJSON === "1" || value === true ? "Yes" : "No";
  if (field.fieldtype === "JSON") return JSON.stringify(value, null, 2);
  return value.rawJSON ?? String(value);
}
