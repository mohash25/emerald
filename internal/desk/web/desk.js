import { listDocTypes, signedInActor } from "./api.js";
import { renderNavigation } from "./workspace/navigation.js";
import { bindAccount, showDesk, showError, showLogin, showStatus } from "./workspace/shell.js";
import { openDocTypeEditor } from "./doctype/editor.js";
import { openForm } from "./form/record.js";

async function start() {
  try {
    showDesk(await signedInActor());
  } catch (error) {
    showLogin();
    if (error.type !== "PermissionError") showError(error);
    return;
  }

  try {
    const page = new URLSearchParams(location.search);
    const names = await listDocTypes();
    const editing = page.get("view") === "new-doctype";
    const doctype = editing ? null : page.get("doctype") || names[0];
    renderNavigation(names, doctype);
    if (editing) openDocTypeEditor();
    else if (doctype) await openForm(doctype, page.get("name"));
    else showStatus("Create a DocType to get started.");
  } catch (error) {
    showError(error);
  }
}

bindAccount();
start();
