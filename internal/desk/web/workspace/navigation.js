import { element } from "./shell.js";

export function recordURL(doctype, name, view) {
  const query = new URLSearchParams({ doctype });
  if (name) query.set("name", name);
  if (view) query.set("view", view);
  return "/desk?" + query;
}

export function renderNavigation(names, active) {
  const nav = element("doctypes");
  for (const name of names) {
    const link = document.createElement("a");
    link.href = recordURL(name);
    link.textContent = name;
    if (name === active) link.setAttribute("aria-current", "page");
    nav.append(link);
  }
}
