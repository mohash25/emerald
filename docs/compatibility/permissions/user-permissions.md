# User Permissions and permission DocTypes

[Evidence index](../../COMPATIBILITY.md)

## User Permissions for linked records

Pinned Frappe v16.61.0 let a role-authorized buyer see Company A, Company
B and requests with an empty optional Company Link before any restriction.
A rule for Company A scoped to Purchase Request filtered those requests
and their Company suggestions. It kept Company B accessible from other
contexts and kept the empty optional Link visible. A global rule filtered
Company B in all tested contexts. Removing the last rule restored the
original results. Creating, moving or deleting a restricted request
returned HTTP 403, and the failed update preserved the saved record.

Emerald matched those outcomes with two disposable PostgreSQL sites.
The comparison includes a page filled from allowed results and independent
rules for matching company IDs on both sites. Chrome exercised assigning
Company A from Desk, then moving the same signed-in buyer to Company B
and verifying list, Link lookup and named read behavior.

The slice covers static parent Links with Frappe's default non-strict
handling of empty Links. Emerald stores the rules in `tabUser Permission`.
Realtime document delivery reuses the named read decision. A restricted
live list with no explicit read shares continues to suppress
document-bearing updates. See [Document sharing](sharing.md#document-sharing)
for per-record delivery checks for shared lists.

Replay with `EMERALD_USER_PERMISSION_ORACLE`, `EMERALD_USER_PERMISSION_DSN`
and `EMERALD_USER_PERMISSION_SITE_B_DSN`.


## Permission DocTypes

The pinned Frappe oracle verified the Core definitions and saved records.
`User.roles` contains `Has Role` child records and `DocType.permissions`
contains `DocPerm` child records. `Custom DocPerm` and `User Permission`
have their own document names. `Custom DocPerm.parent` identifies the
DocType, and `User Permission.for_value` is a Dynamic Link controlled by
`allow`. Deletion of a record referenced by a User Permission returned
HTTP 417 `LinkExistsError`.

Emerald's fresh-site setup synchronizes its Core definitions through the
schema layer. The document reader hydrated both child relationships,
and Desk administration wrote individual permission documents. PostgreSQL
verified the metadata, row relationships, record identities, first custom
override, a second bootstrap and the linked-target deletion result.
The existing role and User Permission differential cases used the new
storage. Chrome verified adding and changing a restriction from Desk.

The built-in definitions cover the permission-related fields of these
models. In this slice, the demo supplies User identities and the
permission managers own mutations to these system records. General
User administration and Frappe's complete Core metadata and lifecycle
remain separate. Use a fresh development database for this schema.

Replay with `EMERALD_PERMISSION_MODEL_DSN` and
`EMERALD_PERMISSION_MODEL_ORACLE`.
