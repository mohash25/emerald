import { loadShares, setReadShare } from "../api.js";
import { element, runAction, showStatus } from "../workspace/shell.js";

export async function showSharing(doctype, name) {
  let current;
  try {
    current = await loadShares(doctype, name);
  } catch (error) {
    if (error.type === "DoesNotExistError") return;
    throw error;
  }
  if (!current.emerald_can_share) return;

  const panel = element("document-sharing");
  const form = element("share-form");
  const list = element("shared-users");
  const render = ({ message, emerald_can_share }) => {
    panel.hidden = !emerald_can_share;
    list.replaceChildren();
    for (const share of message) {
      const entry = document.createElement("li");
      entry.textContent = share.user + " ";
      const revoke = document.createElement("button");
      revoke.textContent = "Revoke read access";
      revoke.type = "button";
      revoke.className = "secondary";
      revoke.setAttribute("aria-label", "Revoke read access for " + share.user);
      revoke.addEventListener("click", () => runAction(revoke, async () => {
        await setReadShare(doctype, name, share.user, false);
        render(await loadShares(doctype, name));
        showStatus("Share revoked.");
      }));
      entry.append(revoke);
      list.append(entry);
    }
  };
  render(current);
  form.addEventListener("submit", event => {
    event.preventDefault();
    return runAction(form.querySelector("button[type=submit]"), async () => {
      await setReadShare(doctype, name, form.elements.user.value.trim(), true);
      form.reset();
      render(await loadShares(doctype, name));
      showStatus("Record shared for reading.");
    });
  });
}
