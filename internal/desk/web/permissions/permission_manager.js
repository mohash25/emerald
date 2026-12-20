import { loadRolePermissions, saveRolePermissions } from "../api.js";
import { element, runAction, showStatus } from "../workspace/shell.js";

export function openPermissionEditor(names) {
  const form = element("permissions-form");
  const settings = element("permission-settings");
  let loaded;
  element("permissions-page").hidden = false;
  element("manage-permissions").setAttribute("aria-current", "page");

  const { user, role, doctype, assigned, read, select, create, write } = form.elements;
  const remove = form.elements.delete;
  doctype.add(new Option("Select a DocType", ""));
  for (const name of names) doctype.add(new Option(name, name));

  const reset = () => {
    loaded = null;
    settings.hidden = true;
  };
  for (const control of [user, role, doctype]) control.addEventListener("input", reset);

  form.addEventListener("submit", event => {
    event.preventDefault();
    reset();
    return runAction(element("load-permissions"), async () => {
      const key = { user: user.value.trim(), role: role.value.trim(), doctype: doctype.value };
      const result = await loadRolePermissions(key);
      if (key.user !== user.value.trim() || key.role !== role.value.trim() || key.doctype !== doctype.value) return;
      loaded = key;
      assigned.checked = result.assigned;
      read.checked = result.read;
      select.checked = result.select;
      create.checked = result.create;
      write.value = ruleOption(result.write);
      remove.value = ruleOption(result.delete);
      settings.hidden = false;
    });
  });
  element("save-permissions").addEventListener("click", () => {
    if (!loaded) return;
    return runAction(element("save-permissions"), async () => {
      await saveRolePermissions({
        ...loaded, assigned: assigned.checked, read: read.checked, select: select.checked,
        create: create.checked, write: writeRule(write.value), delete: writeRule(remove.value),
      });
      showStatus("Permissions saved.");
    });
  });
}


function ruleOption(rule) {
  if (!rule?.allowed) return "denied";
  return rule.if_owner ? "owner" : "all";
}

function writeRule(option) {
  return { allowed: option !== "denied", if_owner: option === "owner" };
}
