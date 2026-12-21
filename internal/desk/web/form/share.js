import { addShare, loadDocInfo, loadShares, setSharePermission } from "../api.js";
import { element, runAction, showStatus } from "../workspace/shell.js";

// Load the role decisions and share rows used by the record page.
export async function loadRecordInfo(doctype, name) {
  try {
    return await loadDocInfo(doctype, name);
  } catch (error) {
    // Sites without the configured share engine can still display the record.
    if (error.type === "DoesNotExistError") return null;
    throw error;
  }
}

// Bind the share controls for an actor who can administer this record's grants.
export function showSharing(doctype, name, actor, info, canWrite) {
  if (!info) return;
  // Form info keeps role rights and DocShare rows separate. Only a grant
  // addressed to this actor can add delegated Share.
  if (!info.permissions.share && !info.shared.some(grant => grant.user === actor && grant.share)) return;

  const panel = element("document-sharing");
  const form = element("share-form");
  const list = element("shared-users");
  const everyone = element("everyone-access");
  const everyoneRead = everyone.querySelector("[name=read]");
  const everyoneWrite = everyone.querySelector("[name=write]");
  everyoneWrite.disabled = !canWrite;
  const write = form.elements.write;
  const share = form.elements.share;
  panel.hidden = false;
  write.closest("label").hidden = !canWrite;
  write.disabled = !canWrite;
  // Render the committed Everyone row in the checkboxes and individual rows
  // in the list. The server can change both rights in one operation.
  const render = shares => {
    list.replaceChildren();
    const globalShare = shares.find(share => share.everyone);
    everyoneRead.checked = Boolean(globalShare?.read);
    everyoneWrite.checked = Boolean(globalShare?.write);
    for (const share of shares) {
      if (share.everyone) continue;
      const entry = document.createElement("li");
      const rights = ["Read"];
      if (share.write) rights.push("Write");
      if (share.share) rights.push("Share");
      entry.textContent = share.user + " (" + rights.join(rights.length > 2 ? ", " : " and ") + ") ";
      if (share.write) entry.append(permissionButton(share.user, "write", false));
      entry.append(permissionButton(share.user, "share", !share.share));
      entry.append(permissionButton(share.user, "read", false));
      list.append(entry);
    }
  };

  // Change one right on an existing individual share and reload the stored row.
  function permissionButton(user, permission, enabled) {
    const button = document.createElement("button");
    button.textContent = (enabled ? "Grant " : "Revoke ") + permission + " access";
    button.type = "button";
    button.className = "secondary";
    button.setAttribute("aria-label", button.textContent + " for " + user);
    button.addEventListener("click", () => runAction(button, async () => {
      await setSharePermission(doctype, name, { user }, permission, enabled);
      render(await loadShares(doctype, name));
      if (permission === "share") {
        showStatus(enabled ? "Share permission granted." : "Share permission revoked.");
      } else {
        showStatus(permission === "write" ? "Write access revoked." : "Share revoked.");
      }
    }));
    return button;
  }

  render(info.shared);
  // Serialize the Everyone controls while the server changes the shared row.
  everyone.addEventListener("change", event => {
    const input = event.target;
    const enabled = input.checked;
    return runAction(everyone, async () => {
      try {
        await setSharePermission(doctype, name, { everyone: 1 }, input.name, enabled);
      } finally {
        // Restore both checkboxes from storage, including after a rejected change.
        render(await loadShares(doctype, name));
      }
      showStatus("Everyone access updated.");
    });
  });
  // The email form creates or replaces only the named user's share.
  form.addEventListener("submit", event => {
    event.preventDefault();
    return runAction(form.querySelector("button[type=submit]"), async () => {
      const writable = !write.disabled && write.checked;
      await addShare(doctype, name, form.elements.user.value.trim(), { write: writable, share: share.checked });
      form.reset();
      render(await loadShares(doctype, name));
      showStatus(writable ? "Record shared for reading and writing." : "Record shared for reading.");
    });
  });
}
