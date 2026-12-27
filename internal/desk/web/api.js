const csrfHeader = "X-Frappe-CSRF-Token";
let csrfToken = "";

const errors = new Map(Object.entries({
  AuthenticationError: "Check your username and password.",
  CSRFTokenError: "Refresh the page before trying again.",
  DoesNotExistError: "The requested DocType or record could not be found.",
  DuplicateEntryError: "A DocType with this name already exists.",
  LinkExistsError: "This record is linked to another document.",
  LinkValidationError: "Select an existing record for the Link field.",
  MandatoryError: "Fill in all required fields.",
  NotImplementedError: "This form is unavailable in the demo.",
  PermissionError: "You do not have permission for this action.",
  SessionExpired: "Your session expired. Sign in again.",
  SecurityException: "Too many failed sign-in attempts. Try again in 60 seconds.",
  TimestampMismatchError: "This record changed. Reopen it before saving your changes.",
  UniqueFieldnameError: "Give each field a different name.",
  ValidationError: "Check the values you entered.",
}));

// Send a same-origin Desk request and maintain the browser session and error state.
async function request(path, options = {}, reviver) {
  const response = await fetch(path, { credentials: "same-origin", ...options });
  const body = JSON.parse(await response.text(), reviver);
  if (!response.ok) {
    const error = new Error(body.message || errors.get(body.exc_type) || "Emerald could not complete the request.");
    error.type = body.exc_type;
    throw error;
  }
  csrfToken = response.headers.get(csrfHeader) || csrfToken;
  return body;
}

// Build the Frappe resource URL for an encoded DocType name.
function resource(doctype) {
  return "/api/resource/" + encodeURIComponent(doctype);
}

// Post a creation payload with the active CSRF token.
function create(doctype, body) {
  return request(resource(doctype), {
    method: "POST",
    headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
    body,
  });
}

// Discard the browser's in-memory CSRF token.
export function clearSession() {
  csrfToken = "";
}

// Resolve the current actor through the session endpoint.
export async function signedInActor() {
  const { message } = await request("/api/method/frappe.auth.get_logged_user");
  return message;
}

// Submit the Desk login form using Frappe's credential argument names.
export function signIn(form) {
  return request("/api/method/login", {
    method: "POST",
    body: new URLSearchParams(new FormData(form)),
  });
}

// Revoke the active browser session through the logout endpoint.
export function signOut() {
  return request("/api/method/logout", {
    method: "POST",
    headers: { [csrfHeader]: csrfToken },
  });
}

// Load the regular DocTypes available to the signed-in actor.
export async function listDocTypes() {
  const { message } = await request("/api/method/emerald.desk.list_doctypes");
  return message;
}

// Load child DocTypes selectable as Table targets during authoring.
export async function listChildDocTypes() {
  const { message } = await request("/api/method/emerald.desk.list_child_doctypes");
  return message;
}

// Request permission-filtered suggestions for one configured Link field.
export async function searchLink(source, field, text, signal) {
  const query = new URLSearchParams({
    reference_doctype: source,
    link_fieldname: field.fieldname,
    doctype: field.options,
    txt: text,
  });
  const { message } = await request("/api/method/frappe.desk.search.search_link?" + query, { signal });
  return message;
}

// Load the parent form definition and its child metadata bundle.
export async function loadForm(doctype) {
  const query = new URLSearchParams({ doctype, with_parent: "1" });
  const { docs } = await request("/api/method/frappe.desk.form.load.getdoctype?" + query);
  return docs;
}

// Read one document and preserve numeric literals for later edits.
export async function loadRecord(doctype, name) {
  if (name === "." || name === "..") throw new Error(errors.get("DoesNotExistError"));
  const { data } = await request(resource(doctype) + "/" + encodeURIComponent(name), {}, (_key, value, context) => {
    // The literal preserves currency and numeric JSON beyond JavaScript's precision.
    return typeof value === "number" ? JSON.rawJSON(context.source) : value;
  });
  return data;
}

// Insert a document and unwrap the returned resource.
export async function createRecord(doctype, body) {
  const { data } = await create(doctype, body);
  return data;
}

// Publish a custom DocType through the DocType resource endpoint.
export function createDocType(draft) {
  return createRecord("DocType", JSON.stringify(draft));
}

// Load one permitted page with the selected fields, offset, and sort order.
export async function listRecords(doctype, fields, start, limit, order) {
  const query = new URLSearchParams({
    fields: JSON.stringify(fields),
    limit_start: start,
    limit_page_length: limit,
  });
  if (order) query.set("order_by", order);
  const { data } = await request(resource(doctype) + "?" + query);
  return data;
}

// Submit an edit for one named record with the active CSRF token.
export function updateRecord(doctype, name, body) {
  return request(resource(doctype) + "/" + encodeURIComponent(name), {
    method: "PUT",
    headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
    body,
  });
}

// Request deletion of one named draft.
export function deleteRecord(doctype, name) {
  return request(resource(doctype) + "/" + encodeURIComponent(name), {
    method: "DELETE",
    headers: { [csrfHeader]: csrfToken },
  });
}


const permissionsPath = "/api/method/emerald.desk.role_permissions";

// Check whether the active actor may use Desk permission administration.
export async function canManagePermissions() {
  try {
    const { message } = await request(permissionsPath);
    return message === true;
  } catch (error) {
    if (["PermissionError", "DoesNotExistError"].includes(error.type)) return false;
    throw error;
  }
}

// Read the effective rule and assignment for the selected user, role, and DocType.
export async function loadRolePermissions(key) {
  const { message } = await request(permissionsPath + "?" + new URLSearchParams(key));
  return message;
}

// Persist a role rule and assignment through the permission administration endpoint.
export async function saveRolePermissions(settings) {
  const { message } = await request(permissionsPath, {
    method: "PUT",
    headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
    body: JSON.stringify(settings),
  });
  return message;
}


const userPermissionsPath = "/api/method/emerald.desk.user_permissions";

// Read the linked-record restrictions for the selected user.
export async function loadUserPermissions(user) {
  const { message } = await request(userPermissionsPath + "?" + new URLSearchParams({ user }));
  return message;
}

// Grant or remove one linked-record restriction.
export async function saveUserPermission(rule, allowed) {
  const { message } = await request(userPermissionsPath, {
    method: "PUT",
    headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
    body: JSON.stringify({ ...rule, allowed }),
  });
  return message;
}

// Load form permissions and share rows for the current actor.
export async function loadDocInfo(doctype, name) {
  const query = new URLSearchParams({ doctype, name });
  const { docinfo } = await request("/api/method/frappe.desk.form.load.get_docinfo?" + query);
  return docinfo;
}

// Refresh the visible share rows after a grant or revocation.
export async function loadShares(doctype, name) {
  const { message } = await request("/api/method/frappe.share.get_users?" + new URLSearchParams({ doctype, name }));
  return message;
}

// Grant an individual user Read and the requested Write and Share rights.
export function addShare(doctype, name, user, { write, share }) {
  return saveShare("add", { doctype, name, user, write: Number(write), share: Number(share) });
}

// Change one right for a named user or the Everyone row.
export function setSharePermission(doctype, name, target, permission, enabled) {
  return saveShare("set_permission", { doctype, name, ...target, permission_to: permission, value: Number(enabled) });
}

// Send a share mutation with the CSRF token for the active browser session.
function saveShare(method, body) {
  return request("/api/method/frappe.share." + method, {
    method: "POST",
    headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
    body: JSON.stringify(body),
  });
}
