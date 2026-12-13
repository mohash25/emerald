import { clearSession, signIn, signOut } from "../api.js";

export const element = (id) => document.getElementById(id);

export function showStatus(message, error = false) {
  const status = element("status");
  status.textContent = message;
  status.classList.toggle("error", error);
  status.hidden = !message;
}

export function showLogin() {
  clearSession();
  for (const id of ["fields", "document-values", "draft-fields", "doctypes"]) {
    element(id).replaceChildren();
  }
  element("account").hidden = true;
  element("desk").hidden = true;
  element("login").reset();
  element("sign-in").hidden = false;
}

export function showDesk(actor) {
  element("actor").textContent = actor;
  element("account").hidden = false;
  element("desk").hidden = false;
}

export function showError(error) {
  if (error.type === "SessionExpired") showLogin();
  showStatus(error.message, true);
}

export async function runAction(button, action) {
  if (button.disabled) return;
  button.disabled = true;
  showStatus("");
  try {
    await action();
  } catch (error) {
    showError(error);
  } finally {
    button.disabled = false;
  }
}

export function bindAccount() {
  const form = element("login");
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    await runAction(form.querySelector("button[type=submit]"), async () => {
      await signIn(form);
      location.reload();
    });
    form.elements.pwd.value = "";
  });

  const logout = element("sign-out");
  logout.addEventListener("click", () => runAction(logout, async () => {
    await signOut();
    location.reload();
  }));

  window.addEventListener("pageshow", (event) => {
    if (event.persisted) location.reload();
  });
}
