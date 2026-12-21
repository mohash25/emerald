import { addShare, loadDocInfo, loadShares, revokeSharePermission } from "../api.js";
import { element, runAction, showStatus } from "../workspace/shell.js";

export async function loadRecordInfo(doctype, name) {
  try {
    return await loadDocInfo(doctype, name);
  } catch (error) {
    if (error.type === "DoesNotExistError") return null;
    throw error;
  }
}

export function showSharing(doctype, name, info, canWrite) {
  if (!info?.permissions.share) return;

  const panel = element("document-sharing");
  const form = element("share-form");
  const list = element("shared-users");
  const write = form.elements.write;
  panel.hidden = false;
  write.closest("label").hidden = !canWrite;
  write.disabled = !canWrite;
  const render = shares => {
    list.replaceChildren();
    for (const share of shares) {
      const entry = document.createElement("li");
      entry.textContent = share.user + (share.write ? " (Read and Write) " : " (Read) ");
      if (share.write) entry.append(revokeButton(share.user, "write"));
      entry.append(revokeButton(share.user, "read"));
      list.append(entry);
    }
  };

  function revokeButton(user, permission) {
    const button = document.createElement("button");
    button.textContent = "Revoke " + permission + " access";
    button.type = "button";
    button.className = "secondary";
    button.setAttribute("aria-label", button.textContent + " for " + user);
    button.addEventListener("click", () => runAction(button, async () => {
      await revokeSharePermission(doctype, name, user, permission);
      render(await loadShares(doctype, name));
      showStatus(permission === "write" ? "Write access revoked." : "Share revoked.");
    }));
    return button;
  }

  render(info.shared);
  form.addEventListener("submit", event => {
    event.preventDefault();
    return runAction(form.querySelector("button[type=submit]"), async () => {
      const writable = !write.disabled && write.checked;
      await addShare(doctype, name, form.elements.user.value.trim(), writable);
      form.reset();
      render(await loadShares(doctype, name));
      showStatus(writable ? "Record shared for reading and writing." : "Record shared for reading.");
    });
  });
}
