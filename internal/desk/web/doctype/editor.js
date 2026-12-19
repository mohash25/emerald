import { createDocType } from "../api.js";
import { recordURL } from "../workspace/navigation.js";
import { element, runAction } from "../workspace/shell.js";
import { fieldTypes } from "../form/controls.js";

export function openDocTypeEditor() {
  element("doctype-page").hidden = false;
  element("new-doctype").setAttribute("aria-current", "page");
  const form = element("doctype-form");
  const rows = element("draft-fields");

  const renumber = () => {
    for (const [index, row] of [...rows.children].entries()) {
      row.querySelector("legend").textContent = "Field " + (index + 1);
      row.querySelector(".remove-field").disabled = rows.children.length === 1;
    }
  };
  const addField = () => {
    const row = element("draft-field").content.firstElementChild.cloneNode(true);
    const label = row.querySelector("[name=label]");
    const name = row.querySelector("[name=fieldname]");
    const type = row.querySelector("[name=fieldtype]");
    const options = row.querySelector("[name=options]");
    for (const fieldType of fieldTypes) type.add(new Option(fieldType, fieldType));
    let suggested = "";
    label.addEventListener("input", () => {
      if (name.value !== suggested) return;
      suggested = label.value.trim().toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/_+$/, "");
      name.value = suggested;
    });
    type.addEventListener("change", () => {
      options.disabled = type.value !== "Select";
      options.closest("label").hidden = options.disabled;
      options.required = !options.disabled;
    });
    row.querySelector(".remove-field").addEventListener("click", () => {
      row.remove();
      renumber();
      element("add-field").focus();
    });
    rows.append(row);
    renumber();
    return label;
  };

  addField();
  element("add-field").addEventListener("click", () => addField().focus());
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    return runAction(form.querySelector("button[type=submit]"), async () => {
      const fields = [...rows.children].map((row) => {
        const input = (name) => row.querySelector("[name=" + name + "]");
        const options = input("options");
        return {
          label: input("label").value.trim(),
          fieldname: input("fieldname").value,
          fieldtype: input("fieldtype").value,
          reqd: Number(input("required").checked),
          options: options.disabled ? "" : options.value.split(/\r?\n/).map((line) => line.trim()).filter(Boolean).join("\n"),
        };
      });
      const doctype = await createDocType({
        name: form.elements.name.value.trim(),
        module: form.elements.module.value.trim(),
        fields,
      });
      location.assign(recordURL(doctype.name, "", "new-record"));
    });
  });
}
