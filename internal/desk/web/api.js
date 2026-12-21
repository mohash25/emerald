const csrfHeader = "X-Frappe-CSRF-Token";
let csrfToken = "";

const errors = new Map(Object.entries({
  AuthenticationError: "Check your email and demo token.",
  CSRFTokenError: "Refresh the page before trying again.",
  DoesNotExistError: "The requested DocType or record could not be found.",
  DuplicateEntryError: "A DocType with this name already exists.",
  LinkExistsError: "This record is linked to another document.",
  LinkValidationError: "Select an existing record for the Link field.",
  MandatoryError: "Fill in all required fields.",
  NotImplementedError: "This form is unavailable in the demo.",
  PermissionError: "You do not have permission for this action.",
  SessionExpired: "Your session expired. Sign in again.",
  TimestampMismatchError: "This record changed. Reopen it before saving your changes.",
  UniqueFieldnameError: "Give each field a different name.",
  ValidationError: "Check the values you entered.",
}));

async function request(path, options = {}, reviver) {
  const response = await fetch(path, { credentials: "same-origin", ...options });
  const body = JSON.parse(await response.text(), reviver);
  if (!response.ok) {
    const error = new Error(errors.get(body.exc_type) || "Emerald could not complete the request.");
    error.type = body.exc_type;
    throw error;
  }
  csrfToken = response.headers.get(csrfHeader) || csrfToken;
  return body;
}

function resource(doctype) {
  return "/api/resource/" + encodeURIComponent(doctype);
}

function create(doctype, body) {
  return request(resource(doctype), {
    method: "POST",
    headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
    body,
  });
}

export function clearSession() {
  csrfToken = "";
}

export async function signedInActor() {
  const { message } = await request("/api/method/frappe.auth.get_logged_user");
  return message;
}

export function signIn(form) {
  return request("/api/method/login", {
    method: "POST",
    body: new URLSearchParams(new FormData(form)),
  });
}

export function signOut() {
  return request("/api/method/logout", {
    method: "POST",
    headers: { [csrfHeader]: csrfToken },
  });
}

export async function listDocTypes() {
  const { message } = await request("/api/method/emerald.desk.list_doctypes");
  return message;
}

export async function listChildDocTypes() {
  const { message } = await request("/api/method/emerald.desk.list_child_doctypes");
  return message;
}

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

export async function loadForm(doctype) {
  const query = new URLSearchParams({ doctype, with_parent: "1" });
  const { docs } = await request("/api/method/frappe.desk.form.load.getdoctype?" + query);
  return docs;
}

export async function loadRecord(doctype, name) {
  if (name === "." || name === "..") throw new Error(errors.get("DoesNotExistError"));
  const { data } = await request(resource(doctype) + "/" + encodeURIComponent(name), {}, (_key, value, context) => {
    // The literal preserves currency and numeric JSON beyond JavaScript's precision.
    return typeof value === "number" ? JSON.rawJSON(context.source) : value;
  });
  return data;
}

export async function createRecord(doctype, body) {
  const { data } = await create(doctype, body);
  return data;
}

export function createDocType(draft) {
  return createRecord("DocType", JSON.stringify(draft));
}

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

export function updateRecord(doctype, name, body) {
  return request(resource(doctype) + "/" + encodeURIComponent(name), {
    method: "PUT",
    headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
    body,
  });
}

export function deleteRecord(doctype, name) {
  return request(resource(doctype) + "/" + encodeURIComponent(name), {
    method: "DELETE",
    headers: { [csrfHeader]: csrfToken },
  });
}


const permissionsPath = "/api/method/emerald.desk.role_permissions";

export async function canManagePermissions() {
  try {
    const { message } = await request(permissionsPath);
    return message === true;
  } catch (error) {
    if (["PermissionError", "DoesNotExistError"].includes(error.type)) return false;
    throw error;
  }
}

export async function loadRolePermissions(key) {
  const { message } = await request(permissionsPath + "?" + new URLSearchParams(key));
  return message;
}

export async function saveRolePermissions(settings) {
  const { message } = await request(permissionsPath, {
    method: "PUT",
    headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
    body: JSON.stringify(settings),
  });
  return message;
}


const userPermissionsPath = "/api/method/emerald.desk.user_permissions";

export async function loadUserPermissions(user) {
  const { message } = await request(userPermissionsPath + "?" + new URLSearchParams({ user }));
  return message;
}

export async function saveUserPermission(rule, allowed) {
  const { message } = await request(userPermissionsPath, {
    method: "PUT",
    headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
    body: JSON.stringify({ ...rule, allowed }),
  });
  return message;
}

export async function loadDocInfo(doctype, name) {
  const query = new URLSearchParams({ doctype, name });
  const { docinfo } = await request("/api/method/frappe.desk.form.load.get_docinfo?" + query);
  return docinfo;
}

export async function loadShares(doctype, name) {
  const { message } = await request("/api/method/frappe.share.get_users?" + new URLSearchParams({ doctype, name }));
  return message;
}

export function addShare(doctype, name, user, write) {
  return saveShare("add", { doctype, name, user, write: Number(write) });
}

export function revokeSharePermission(doctype, name, user, permission) {
  return saveShare("set_permission", { doctype, name, user, permission_to: permission, value: 0 });
}

function saveShare(method, body) {
  return request("/api/method/frappe.share." + method, {
    method: "POST",
    headers: { "Content-Type": "application/json", [csrfHeader]: csrfToken },
    body: JSON.stringify(body),
  });
}
