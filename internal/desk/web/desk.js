import { canManagePermissions, listDocTypes, loadForm, signedInActor } from "./api.js";
import { renderNavigation } from "./workspace/navigation.js";
import { bindAccount, element, showDesk, showError, showLogin, showStatus } from "./workspace/shell.js";
import { openDocTypeEditor } from "./doctype/editor.js";
import { openUserPermissionManager } from "./permissions/user_permission_manager.js";
import { openPermissionEditor } from "./permissions/permission_manager.js";
import { openList } from "./list/records.js";
import { openForm } from "./form/record.js";

// Resolve the browser session and open the Desk view selected by the URL.
async function start() {
  let actor;
  try {
    actor = await signedInActor();
    showDesk(actor);
  } catch (error) {
    showLogin();
    if (error.type !== "PermissionError") showError(error);
    return;
  }

  try {
    const page = new URLSearchParams(location.search);
    const [names, canManage] = await Promise.all([listDocTypes(), canManagePermissions()]);
    element("manage-permissions").hidden = !canManage;
    element("manage-user-permissions").hidden = !canManage;
    const permissions = page.get("view") === "permissions";
    const userPermissions = page.get("view") === "user-permissions";
    const editing = page.get("view") === "new-doctype";
    const doctype = editing || permissions || userPermissions ? null : page.get("doctype") || names[0];
    renderNavigation(names, doctype);
    if (permissions || userPermissions) {
      if (!canManage) throw new Error("You do not have permission for this action.");
      if (userPermissions) openUserPermissionManager(names);
      else openPermissionEditor(names);
    } else if (editing) openDocTypeEditor();
    else if (doctype) {
      const loaded = await loadForm(doctype);
      const [form] = loaded;
      if (form.issingle) await openForm(doctype, doctype, actor, page.get("view") === "edit-record", loaded);
      else if (page.has("name") || page.get("view") === "new-record") {
        await openForm(doctype, page.get("name"), actor, page.get("view") === "edit-record", loaded);
      } else await openList(doctype, Number(page.get("start")), loaded);
    }
    else showStatus("Create a DocType to get started.");
  } catch (error) {
    showError(error);
  }
}

bindAccount();
start();
