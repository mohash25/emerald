import { createDocType, listChildDocTypes, listDocTypes } from "../api.js";
import { recordURL } from "../workspace/navigation.js";
import { element, runAction, showError, showStatus } from "../workspace/shell.js";
import { fieldTypes } from "../form/controls.js";

// Render the DocType draft editor and publish its definition through the resource API.
export function openDocTypeEditor() {
  element("doctype-page").hidden = false;
  element("new-doctype").setAttribute("aria-current", "page");
  const form = element("doctype-form");
  const rows = element("draft-fields");
  const isChild = form.elements.istable;

  // Keep displayed field positions aligned with the current editor row order.
  const renumber = () => {
    for (const [index, row] of [...rows.children].entries()) {
      row.querySelector("legend").textContent = "Field " + (index + 1);
      row.querySelector(".remove-field").disabled = rows.children.length === 1;
    }
  };
  // Append controls for one draft field definition.
  const addField = () => {
    const row = element("draft-field").content.firstElementChild.cloneNode(true);
    const label = row.querySelector("[name=label]");
    const name = row.querySelector("[name=fieldname]");
    const type = row.querySelector("[name=fieldtype]");
    const options = row.querySelector("[name=options]");
    const target = row.querySelector("[name=child_type]");
    const linkTarget = row.querySelector("[name=link_type]");
    const title = row.querySelector("[name=record_title]");
    title.disabled = isChild.checked;
    title.closest("label").hidden = title.disabled;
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
      title.disabled = isChild.checked || type.value !== "Data";
      title.closest("label").hidden = title.disabled;
      if (title.disabled) title.checked = false;
      linkTarget.disabled = type.value !== "Link";
      linkTarget.closest("label").hidden = linkTarget.disabled;
      linkTarget.required = !linkTarget.disabled;
      target.disabled = type.value !== "Table";
      target.closest("label").hidden = target.disabled;
      target.required = !target.disabled;
      options.disabled = type.value !== "Select";
      options.closest("label").hidden = options.disabled;
      options.required = !options.disabled;
      if (target.disabled && linkTarget.disabled) return;
      const table = !target.disabled;
      const picker = table ? target : linkTarget;
      const previousTarget = picker.value;
      picker.replaceChildren(new Option("Loading DocTypes…", ""));
      try {
        const names = await (table ? listChildDocTypes() : listDocTypes());
        const kind = table ? "child DocType" : "DocType";
        picker.replaceChildren(new Option(names.length ? "Select a " + kind : "Create a " + kind + " first", ""));
        for (const name of names) picker.add(new Option(name, name));
        if (names.includes(previousTarget)) picker.value = previousTarget;
      } catch (error) {
        picker.replaceChildren(new Option("Could not load DocTypes", ""));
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
      if (isChild.checked && type.value === "Table") type.value = "Data";
      type.dispatchEvent(new Event("change"));
    }
  });
  element("add-field").addEventListener("click", () => addField().focus());
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    return runAction(form.querySelector("button[type=submit]"), async () => {
      const fields = [...rows.children].map((row) => {
        // Find the named control within the field row being serialized.
        const input = (name) => row.querySelector("[name=" + name + "]");
        const options = input("options");
        return {
          label: input("label").value.trim(),
          fieldname: input("fieldname").value,
          fieldtype: input("fieldtype").value,
          reqd: Number(input("required").checked),
          permlevel: Number(input("permlevel").value),
          options: input("fieldtype").value === "Table" ? input("child_type").value :
            input("fieldtype").value === "Link" ? input("link_type").value :
            options.disabled ? "" : options.value.split(/\r?\n/).map((line) => line.trim()).filter(Boolean).join("\n"),
        };
      });
      const titleRow = rows.querySelector("[name=record_title]:checked")?.closest("fieldset");
      const titleField = titleRow?.querySelector("[name=fieldname]").value || "";
      const doctype = await createDocType({
        name: form.elements.name.value.trim(),
        module: form.elements.module.value.trim(),
        istable: Number(isChild.checked),
        title_field: titleField,
        show_title_field_in_link: Number(Boolean(titleField)),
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
