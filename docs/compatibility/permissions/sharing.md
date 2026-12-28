# Document shares

[Evidence index](../../COMPATIBILITY.md)

## Document sharing

The pinned Frappe oracle created an individual read-only `DocShare`
through `frappe.share.add` and removed it with
`frappe.share.set_permission`. A recipient without a role grant could
read, list and find the shared record. Another record remained denied,
as did edits and attempts to grant or revoke the share. Protected fields
stayed out of the response. A share also made the exact record visible
when its Company fell outside the recipient's User Permission scope.

Emerald registers the Core DocShare definition during model sync.
Its permission engine combines the named share with the actor's normal
query scope before pagination. The PostgreSQL tests verify the native
outcomes, persisted share identity, revocation and two-site isolation.
Socket.IO rechecks the named record when delivering a share-constrained
list event. A delete that removes the shared document also removes its
shares. Chrome verified that a recipient's live list refreshed for a
shared record and that revocation denied the next read.

The read-only baseline covers a single user on regular draft documents.
Submit, delegated Share, Everyone, email notifications and timeline
comments are outside the covered workflow.

Replay with `EMERALD_DOCSHARE_ORACLE`, `EMERALD_DOCSHARE_DSN` and
`EMERALD_DOCSHARE_SITE_B_DSN`.

## Individual Write shares

Frappe v16.61.0 checks the grantor's permissions in `frappe.share` and
cascades Write to Read in the Core DocShare controller. The native
probe confirmed that a grantor with Share and without Write cannot
grant Write. The recipient could save a regular field on the shared
record. Frappe restored a submitted level-1 value to its stored value
and denied editing another record. Revoking Write retained Read.
Revoking Read removed both rights.

Emerald uses the existing Core DocShare record, the `frappe.share`
methods and the document update transaction. The permission engine
checks the named Write share and supplies the actor's role-based field
levels to the existing update policy. The two-site PostgreSQL replay
checked grant and revocation, field protection and site isolation.
Chrome verified granting through **Allow editing**, saving as the
recipient, and rejection of the next save after Write was revoked.

The site binding follows Frappe's `app.init_request` and `frappe.connect`.
Emerald pairs a site with its database and engine at the web boundary.
Share operations open transactions on that engine's database. The
document policy entry points that receive a caller-owned transaction
still validate the caller's site.

The form path follows `desk.form.load.get_docinfo` and
`public/js/frappe/model/perm.js`. Desk reads role decisions and
stored shares separately and applies the current user's share to its
Edit action. `frappe.share.get_users` returns the DocShare rows in
`message`. The replay checks those rows, the form's sharing-related
permissions and the unreadable-record outcomes on both routes.

The form info endpoint covers the sharing portion of the Frappe
response. Timeline, attachments and other form info have separate
scope. The replay excludes the dynamic `impersonate` column, which
Frappe installs through Permission Type. Core sync preserves the
DocShare field ordering, defaults and search-index metadata.

For the differential replay, add `EMERALD_WRITE_SHARE_ORACLE` to the
read-only share replay environment.

## Everyone shares

The native Frappe probe exercised `frappe.share.add`,
`frappe.share.set_permission` and the Core DocShare model. A regular
draft has one Everyone row with a null `user`. Two authenticated users
without role grants could read the record and find it in list and Link
results. Guest and the unshared record remained inaccessible. Everyone
Write allowed an ordinary field update while preserving the protected
field. Removing Write kept Read, and removing Everyone Read preserved
the other user's individual Write share.

Emerald uses the same site-bound DocShare transaction and permission
fallback for named reads and writes, lists, Link lookup and realtime
authorization. The two-site PostgreSQL replay verified grantor denial,
reuse of the stored Everyone row, visibility before pagination, field
filtering, independent individual access and revocation. Chrome exercised
the Everyone controls, a live Socket.IO list refresh, a recipient save,
and denial on the next save after Write was revoked.

Replay with `EMERALD_EVERYONE_SHARE_ORACLE`, the two disposable DocShare
DSNs, and `EMERALD_PERMISSION_REDIS_URL` for realtime authorization.

## Delegated Share

Frappe's `frappe.share` methods check the grantor's effective Share right
on the record. The permission engine can obtain that right from a named
DocShare, and the Core DocShare controller makes Share imply Read. Desk
gets role permissions and share rows separately through form document
info, then applies the row for the signed-in user. Emerald follows those
boundaries through the site-bound share transaction, the same DocShare
fields and the existing Desk form info endpoint.

The pinned native probe confirmed that a user with Read and Share could
grant Read and Share on the same draft. It denied a grant of Write when
the grantor lacked Write and denied sharing another draft. Revoking
Share preserved Read and the grants previously issued to other users.
Revoking Read removed the selected grant and its delegated rights.
The two-site PostgreSQL replay compared those outcomes and confirmed
that the grant on the first site left the second site unaffected.
Chrome verified granting Share from Desk, delegating to a second user,
revoking Share, and denial from the recipient's already-open panel.

This slice grants delegated Share to individual users. Replay with
`EMERALD_DELEGATED_SHARE_ORACLE` alongside the Everyone share fixtures.
