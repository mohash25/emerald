# Static Link fields

[Evidence index](../../COMPATIBILITY.md)

Pinned Frappe `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` exposed the
configured title as a suggestion label and stored the target document
name. A native test used an owner-only user to search overlapping
supplier titles. Only the user's own record appeared. An optional Link
could be left empty or cleared. Creating or saving with a missing target
returned HTTP 417 `LinkValidationError`, and the previous Link survived
the failed save.

Emerald compared those outcomes using `EMERALD_LINK_ORACLE`, the
disposable demo database and a second site database. The PostgreSQL test
also verified that a target present only on the other site was absent
from lookup and failed save validation. Search uses literal substring
matching on the document name and its readable configured title, with
name-prefix matches first. It applies list access before paging. Save
validation checks target existence in the current site transaction.
Chrome verified authoring the Link, searching by title, selecting a
supplier, and reopening and following the saved Link.

This slice covers regular draft forms. Dynamic Link, child-row Link
fields, custom search queries, additional metadata search fields, and
reverse-link handling for rename and deletion have separate scope.

## Link fields in child rows

Pinned Frappe `8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` accepted a
static Link on a custom child DocType. Its search method accepted the
child as `reference_doctype` and returned only the owner's matching
Item. The parent could save a valid Link and an optional empty Link, and
could clear and relink retained rows. A missing Item in the second row
returned HTTP 417 `LinkValidationError` on create and update. The
rejected update preserved the earlier row's quantity and the parent
title.

Emerald's PostgreSQL test matched the search result, error status and
type, and persisted state. The comparison normalizes generated names
and error-message text. The test also checked that a valid Item on
another site cannot satisfy the Link and that a rejected create leaves
neither a parent nor any rows. Chrome verified creating the child
field, choosing a record by title, reopening and following the saved
Link, and rejecting a bad second row without changing the first.

To replay, set `EMERALD_CHILD_LINK_ORACLE`, `EMERALD_CHILD_LINK_DSN`
and `EMERALD_CHILD_LINK_SITE_B_DSN` with separate disposable databases.
