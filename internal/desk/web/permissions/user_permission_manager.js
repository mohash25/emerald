import { listRecords, loadForm, loadUserPermissions, saveUserPermission } from "../api.js";
import { element, runAction, showError, showStatus } from "../workspace/shell.js";

// Bind the User Permission editor to the chosen user and allowed linked records.
export function openUserPermissionManager(names) {
  const form = element("user-permissions-form");
  const results = element("user-permissions-results");
  const empty = element("user-permissions-empty");
  const choices = element("user-permission-values");
  const { user, allow, for_value: value, applicable_for: applicable } = form.elements;
  element("user-permissions-page").hidden = false;
  element("manage-user-permissions").setAttribute("aria-current", "page");

  allow.add(new Option("Select a DocType", ""));
  applicable.add(new Option("All DocTypes", ""));
  for (const name of names) {
    allow.add(new Option(name, name));
    applicable.add(new Option(name, name));
  }

  // Render the chosen user's restrictions and bind their removal controls.
  function draw(rules, owner) {
    if (owner !== user.value.trim()) return;
    const body = results.tBodies[0];
    body.replaceChildren();
    for (const rule of rules) {
      const line = body.insertRow();
      for (const text of [rule.allow, rule.for_value, rule.applicable_for || "All DocTypes"]) {
        line.insertCell().textContent = text;
      }
      const remove = document.createElement("button");
      remove.type = "button";
      remove.className = "secondary";
      remove.textContent = "Remove";
      remove.addEventListener("click", () => runAction(remove, async () => {
        draw(await saveUserPermission(rule, false), rule.user);
        showStatus("Restriction removed.");
      }));
      line.insertCell().append(remove);
    }
    results.hidden = rules.length === 0;
    empty.hidden = rules.length !== 0;
  }

  user.addEventListener("input", () => {
    results.hidden = true;
    empty.hidden = true;
  });
  allow.addEventListener("change", async () => {
    const doctype = allow.value;
    choices.replaceChildren();
    value.value = "";
    if (!doctype) return;
    try {
      const [form] = await loadForm(doctype);
      const label = form.title_field || form.fields.find(field => field.fieldname === "title" && field.fieldtype === "Data")?.fieldname;
      const records = await listRecords(doctype, label ? ["name", label] : ["name"], 0, 50);
      if (doctype !== allow.value) return;
      for (const record of records) choices.append(new Option(record[label] || record.name, record.name));
    } catch (error) {
      if (doctype === allow.value) showError(error);
    }
  });

  const load = element("load-user-permissions");
  load.addEventListener("click", () => {
    if (!user.reportValidity()) return;
    return runAction(load, async () => {
      const owner = user.value.trim();
      draw(await loadUserPermissions(owner), owner);
    });
  });
  form.addEventListener("submit", event => {
    event.preventDefault();
    return runAction(form.querySelector("button[type=submit]"), async () => {
      const rule = {
        user: user.value.trim(), allow: allow.value, for_value: value.value.trim(), applicable_for: applicable.value,
      };
      draw(await saveUserPermission(rule, true), rule.user);
      showStatus("Restriction saved.");
    });
  });
}
