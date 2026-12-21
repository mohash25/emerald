import { element } from "./shell.js";

// Build a Desk record route with the DocType, document name, and optional view.
export function recordURL(doctype, name, view) {
  const query = new URLSearchParams({ doctype });
  if (name) query.set("name", name);
  if (view) query.set("view", view);
  return "/desk?" + query;
}

// Render the available DocType links and mark the active route.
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
