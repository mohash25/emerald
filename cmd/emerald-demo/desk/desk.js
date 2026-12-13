const byId = (id) => document.getElementById(id);
const csrfHeader = "X-Frappe-CSRF-Token";
const page = new URLSearchParams(location.search);
const doctype = page.get("doctype") || "Demo Task";
const record = page.get("name");
const resource = "/api/resource/" + encodeURIComponent(doctype);
const newRecord = "/desk?" + new URLSearchParams({ doctype });
let csrfToken = "";

const errors = {
  AuthenticationError: "Check your email and demo token.",
  CSRFTokenError: "Refresh the page before trying again.",
  DoesNotExistError: "The requested DocType or record could not be found.",
  MandatoryError: "Fill in all required fields.",
  NotImplementedError: "This form is unavailable in the demo.",
  PermissionError: "You do not have permission for this action.",
  SessionExpired: "Your session expired. Sign in again.",
  ValidationError: "Check the values you entered.",
};

function showStatus(message, error = false) {
  const status = byId("status");
  status.textContent = message;
  status.classList.toggle("error", error);
  status.hidden = !message;
}

async function request(path, options = {}, reviver) {
  const response = await fetch(path, { credentials: "same-origin", ...options });
  const body = JSON.parse(await response.text(), reviver);
  if (!response.ok) {
    const error = new Error(errors[body.exc_type] || "Emerald could not complete the request.");
    error.type = body.exc_type;
    throw error;
  }
  csrfToken = response.headers.get(csrfHeader) || csrfToken;
  return body;
}

function showLogin() {
  csrfToken = "";
  byId("fields").replaceChildren();
  byId("document-values").replaceChildren();
  byId("account").hidden = true;
  byId("desk").hidden = true;
  byId("login").reset();
  byId("sign-in").hidden = false;
}

// Decode the five entities emitted by the metadata API. Assign the result as
// text so labels and descriptions can never create browser elements.
function metadataText(value) {
  const entities = { "&amp;": "&", "&lt;": "<", "&gt;": ">", "&#34;": '"', "&#39;": "'" };
  return value.replace(/&(?:amp|lt|gt|#34|#39);/g, (entity) => entities[entity]);
}

function fieldLabel(field) {
  return metadataText(field.label || field.fieldname);
}

function inputFor(field) {
  switch (field.fieldtype) {
    case "Select": {
      const select = document.createElement("select");
      // The document creator uses the first static option as the default.
      for (const option of (field.options || "").split("\n")) {
        select.add(new Option(option, option));
      }
      return select;
    }
    case "Text":
    case "Small Text":
    case "Long Text":
    case "JSON": {
      const input = document.createElement("textarea");
      input.rows = 3;
      return input;
    }
    case "Data":
    case "Date":
    case "Check":
    case "Int":
    case "Currency": {
      const input = document.createElement("input");
      if (field.fieldtype === "Date") input.type = "date";
      if (field.fieldtype === "Check") input.type = "checkbox";
      if (field.fieldtype === "Int") input.inputMode = "numeric";
      if (field.fieldtype === "Currency") input.inputMode = "decimal";
      return input;
    }
    default:
      return null;
  }
}

function renderCreate(fields) {
  const inputs = [];
  for (const field of fields) {
    // The demo actor can write level-zero fields. The server still decides
    // which records and fields it will accept on every request.
    if (field.hidden || field.read_only || field.permlevel !== 0) continue;
    const input = inputFor(field);
    if (!input) continue;
    input.name = field.fieldname;
    input.required = Boolean(field.reqd) && input.type !== "checkbox";
    const label = document.createElement("label");
    if (input.type === "checkbox") {
      label.className = "check";
      label.append(input, fieldLabel(field));
    } else {
      label.append(fieldLabel(field), input);
    }
    if (field.description) {
      const help = document.createElement("small");
      help.textContent = metadataText(field.description);
      label.append(help);
    }
    byId("fields").append(label);
    inputs.push({ field, input });
  }

  const form = byId("document-form");
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    await submit(form.querySelector("button[type=submit]"), async () => {
      const parts = [];
      for (const { field, input } of inputs) {
        if (input.value === "" && !input.required && field.fieldtype !== "Select") continue;
        // Keep integer and decimal input as text for Go's exact number decoder.
        // For JSON controls, validate the syntax and send the original literal.
        let value = JSON.stringify(input.type === "checkbox" ? input.checked : input.value);
        if (field.fieldtype === "JSON") {
          try {
            JSON.parse(input.value);
          } catch {
            input.focus();
            throw new Error(fieldLabel(field) + " must contain valid JSON.");
          }
          value = input.value;
        }
        parts.push(JSON.stringify(input.name) + ":" + value);
      }
      const { data } = await request(resource, {
        method: "POST",
        headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
        body: "{" + parts.join(",") + "}",
      });
      location.assign(newRecord + "&" + new URLSearchParams({ name: data.name }));
    });
  });
  form.hidden = false;
}

function preserveNumbers(_key, value, context) {
  // Use the JSON source so currency and numbers inside JSON fields retain
  // their digits when displayed, even beyond JavaScript's numeric precision.
  return typeof value === "number" ? JSON.rawJSON(context.source) : value;
}

function displayValue(field, value) {
  if (value == null || value === "") return "—";
  if (field.fieldtype === "Check") return value.rawJSON === "1" || value === true ? "Yes" : "No";
  if (field.fieldtype === "JSON") return JSON.stringify(value, null, 2);
  return value.rawJSON ?? String(value);
}

async function openRecord(fields) {
  if (record === "." || record === "..") throw new Error(errors.DoesNotExistError);
  const { data } = await request(resource + "/" + encodeURIComponent(record), {}, preserveNumbers);
  const list = byId("document-values");
  for (const field of fields) {
    // Read responses are already filtered by the server's permission engine.
    if (field.hidden || !Object.hasOwn(data, field.fieldname)) continue;
    const label = document.createElement("dt");
    const value = document.createElement("dd");
    label.textContent = fieldLabel(field);
    value.textContent = displayValue(field, data[field.fieldname]);
    list.append(label, value);
  }
  list.hidden = false;
}

async function submit(button, action) {
  if (button.disabled) return;
  button.disabled = true;
  showStatus("");
  try {
    await action();
  } catch (error) {
    if (error.type === "SessionExpired") showLogin();
    showStatus(error.message, true);
  } finally {
    button.disabled = false;
  }
}

byId("login").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  await submit(form.querySelector("button[type=submit]"), async () => {
    await request("/api/method/login", {
      method: "POST",
      body: new URLSearchParams(new FormData(form)),
    });
    location.reload();
  });
  form.elements.pwd.value = "";
});

byId("sign-out").addEventListener("click", async (event) => {
  await submit(event.currentTarget, async () => {
    await request("/api/method/logout", { method: "POST", headers: { [csrfHeader]: csrfToken } });
    location.reload();
  });
});

async function start() {
  try {
    const { message: actor } = await request("/api/method/frappe.auth.get_logged_user");
    byId("actor").textContent = actor;
    byId("account").hidden = false;
  } catch (error) {
    showLogin();
    if (error.type !== "PermissionError") showStatus(error.message, true);
    return;
  }

  byId("doctype-title").textContent = doctype;
  byId("lookup-doctype").value = doctype;
  byId("lookup-name").value = record || "";
  byId("new-record").href = newRecord;
  byId("new-record").hidden = !record;
  for (const link of document.querySelectorAll("nav a")) {
    if (new URL(link.href).searchParams.get("doctype") === doctype) link.setAttribute("aria-current", "page");
  }
  byId("desk").hidden = false;

  try {
    const query = new URLSearchParams({ doctype, with_parent: "1" });
    const { docs: [metadata] } = await request("/api/method/frappe.desk.form.load.getdoctype?" + query);
    if (record) await openRecord(metadata.fields);
    else renderCreate(metadata.fields);
  } catch (error) {
    if (error.type === "SessionExpired") showLogin();
    showStatus(error.message, true);
  }
}

// Revalidate the session when a browser restores this page from its history.
window.addEventListener("pageshow", (event) => {
  if (event.persisted) location.reload();
});

start();
