import { createDocType, listChildDocTypes } from "../api.js";
import { recordURL } from "../workspace/navigation.js";
import { element, runAction, showError, showStatus } from "../workspace/shell.js";
import { fieldTypes } from "../form/controls.js";

export function openDocTypeEditor() {
  element("doctype-page").hidden = false;
  element("new-doctype").setAttribute("aria-current", "page");
  const form = element("doctype-form");
  const rows = element("draft-fields");
  const isChild = form.elements.istable;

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
    const target = row.querySelector("[name=child_type]");
    for (const fieldType of fieldTypes) type.add(new Option(fieldType, fieldType));
    const tableOption = new Option("Table", "Table");
    tableOption.disabled = isChild.checked;
    type.add(tableOption);
    let suggested = "";
    label.addEventListener("input", () => {
      if (name.value !== suggested) return;
      suggested = label.value.trim().toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/_+$/, "");
      name.value = suggested;
    });
    type.addEventListener("change", async () => {
      const previousTarget = target.value;
      target.disabled = type.value !== "Table";
      target.closest("label").hidden = target.disabled;
      target.required = !target.disabled;
      options.disabled = type.value !== "Select";
      options.closest("label").hidden = options.disabled;
      options.required = !options.disabled;
      if (target.disabled) return;
      target.replaceChildren(new Option("Loading child DocTypes…", ""));
      try {
        const names = await listChildDocTypes();
        target.replaceChildren(new Option(names.length ? "Select a child DocType" : "Create a child DocType first", ""));
        for (const name of names) target.add(new Option(name, name));
        if (names.includes(previousTarget)) target.value = previousTarget;
      } catch (error) {
        target.replaceChildren(new Option("Could not load child DocTypes", ""));
        showError(error);
      }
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
  isChild.addEventListener("change", () => {
    for (const type of rows.querySelectorAll("[name=fieldtype]")) {
      type.querySelector('option[value="Table"]').disabled = isChild.checked;
      if (isChild.checked && type.value === "Table") {
        type.value = "Data";
        type.dispatchEvent(new Event("change"));
      }
    }
  });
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
          options: input("fieldtype").value === "Table" ? input("child_type").value :
            options.disabled ? "" : options.value.split(/\r?\n/).map((line) => line.trim()).filter(Boolean).join("\n"),
        };
      });
      const doctype = await createDocType({
        name: form.elements.name.value.trim(),
        module: form.elements.module.value.trim(),
        istable: Number(isChild.checked),
        fields,
      });
      if (doctype.istable) {
        form.reset();
        rows.replaceChildren();
        addField();
        form.elements.name.focus();
        showStatus(doctype.name + " created. Create a parent DocType and choose it in a Table field.");
        return;
      }
      location.assign(recordURL(doctype.name, "", "new-record"));
    });
  });
}
