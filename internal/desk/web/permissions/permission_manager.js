import { loadRolePermissions, saveRolePermissions } from "../api.js";
import { element, runAction, showStatus } from "../workspace/shell.js";

// Bind the role permission form to the selected user's assignment and DocType rules.
export function openPermissionEditor(names) {
  const form = element("permissions-form");
  const settings = element("permission-settings");
  let loaded;
  element("permissions-page").hidden = false;
  element("manage-permissions").setAttribute("aria-current", "page");

  const { user, role, doctype, permlevel, assigned, read, select, create, write, share, field_write: fieldWrite } = form.elements;
  const recordSettings = element("record-permission-settings");
  const fieldWriteSetting = element("field-write-setting");
  const remove = form.elements.delete;
  doctype.add(new Option("Select a DocType", ""));
  for (const name of names) doctype.add(new Option(name, name));

  // Hide the loaded rule as soon as any part of its lookup key changes.
  const reset = () => {
    loaded = null;
    settings.hidden = true;
  };
  for (const control of [user, role, doctype, permlevel]) control.addEventListener("input", reset);

  form.addEventListener("submit", event => {
    event.preventDefault();
    reset();
    return runAction(element("load-permissions"), async () => {
      const key = { user: user.value.trim(), role: role.value.trim(), doctype: doctype.value, permlevel: Number(permlevel.value) };
      const result = await loadRolePermissions(key);
      // An outstanding lookup must not overwrite a newer selection.
      if (key.user !== user.value.trim() || key.role !== role.value.trim() || key.doctype !== doctype.value || key.permlevel !== Number(permlevel.value)) return;
      loaded = key;
      assigned.checked = result.assigned;
      read.checked = result.read;
      select.checked = result.select;
      create.checked = result.create;
      share.checked = result.share;
      write.value = ruleOption(result.write);
      remove.value = ruleOption(result.delete);
      fieldWrite.checked = Boolean(result.write?.allowed);
      recordSettings.hidden = key.permlevel > 0;
      fieldWriteSetting.hidden = key.permlevel === 0;
      element("permission-read-label").textContent = key.permlevel === 0 ? "Read records and lists" : "Read fields at this level";
      settings.hidden = false;
    });
  });
  element("save-permissions").addEventListener("click", () => {
    if (!loaded) return;
    return runAction(element("save-permissions"), async () => {
      const draft = { ...loaded, assigned: assigned.checked, read: read.checked };
      if (loaded.permlevel === 0) {
        Object.assign(draft, {
          select: select.checked, create: create.checked, share: share.checked,
          write: writeRule(write.value), delete: writeRule(remove.value),
        });
      } else {
        draft.write = { allowed: fieldWrite.checked };
      }
      await saveRolePermissions(draft);
      showStatus("Permissions saved.");
    });
  });
}


// Convert a stored permission rule to the corresponding editor option.
function ruleOption(rule) {
  if (!rule?.allowed) return "denied";
  return rule.if_owner ? "owner" : "all";
}

// Convert the editor's option into the Write or Delete rule payload.
function writeRule(option) {
  return { allowed: option !== "denied", if_owner: option === "owner" };
}
