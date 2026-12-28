# Stored Read and Select permissions

[Evidence index](../../COMPATIBILITY.md)

The isolated Frappe v16.61.0 oracle compared users before any grant,
after Select-only and Read grants, and after revocation. Select-only
allowed the configured Link title in lookup and list projections while
denying the named record read and omitting an ordinary custom field
from the list. Read permitted opening the record and expanded the
projection. Removing both privileges denied all three routes.

Emerald replayed those outcomes against PostgreSQL with the IDs and
DocType names mapped across runtimes. The test also rejected a permission
edit by the reader and verified that a grant on another site with the
same DocType and user did not affect the local site. Chrome verified
administrator grant and revocation from Desk with a separate, active
reader session. The local role editor is an Emerald method. It creates
custom rules on first save and leaves the DocType source definition intact.
See [Permission DocTypes](user-permissions.md#permission-doctypes) for the current storage.

This slice edits a user's role assignment and the role's unrestricted
level-zero Read and Select rules. The trusted site configuration selects
the administrator and supplies authenticated identities. The demo provides
two fixture users when a reader token is configured. Creating users,
editing owner and field-level rules, metadata-driven write authorization,
User Permissions and sharing are outside this slice.

Replay the differential test with `EMERALD_PERMISSION_ORACLE`,
`EMERALD_PERMISSION_DSN` and `EMERALD_PERMISSION_SITE_B_DSN`.

## Stored write permissions

Pinned Frappe v16.61.0 allowed Create without allowing a subsequent
record read. Owner-only Write and Delete denied mutations of another
user's record. A second role with unrestricted Write allowed that
record to be updated, and removing the grant restored the denial.

Emerald's PostgreSQL replay matched the tested mutation statuses and
persisted results and checked that grants do not cross sites. A denied
parent update left its child rows intact, and the Redis subscriber saw
events only for successful mutations. Chrome exercised granting the
rules, creating, editing and deleting an owned draft, rejecting an edit
to another user's draft, and revoking Write while an edit form was
already open.

One response difference remains. Frappe's create response included a
submitted field even with a Create-only grant. Emerald returns only the
new identity when the actor lacks record Read, preserving the existing
response filter and the approved authorization boundary. The admin editor
covers level-zero grants, and the existing document lifecycle still
limits which records can be deleted.

Replay with `EMERALD_WRITE_PERMISSION_ORACLE`, the two disposable
permissions DSNs and `EMERALD_PERMISSION_REDIS_URL`.

## Field permission levels

The pinned Frappe v16.61.0 oracle verified that ordinary users can update
level-zero values while unauthorized changes to existing protected
parent and child values are restored. Read-only grants made those
values visible without permitting changes. Write-only grants allowed
a change while keeping the values out of the response. Frappe also
requires a role's level-zero rule before adding its higher-level rule.

Emerald replayed those outcomes on disposable PostgreSQL. It also
verified that list projections and Link title lookup respect the field's
Read level and that a grant never crosses sites. In two Chrome sessions,
an administrator authored both DocTypes, assigned and revoked field
grants, and the reader's parent and child controls reflected the grants.

On create, Frappe reset an unauthorized protected parent value to its
default but retained the submitted protected child value in the tested
case. Emerald discards unauthorized protected input on both the parent
and newly inserted child rows. This difference keeps the approved field
restriction in effect. Desk uses an Emerald metadata property for
writable levels. A child row uses the parent's levels.

Replay with `EMERALD_FIELD_PERMISSION_ORACLE`,
`EMERALD_FIELD_PERMISSION_DSN` and `EMERALD_FIELD_PERMISSION_SITE_B_DSN`.
