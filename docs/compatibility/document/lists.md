# Resource lists

[Evidence index](../../COMPATIBILITY.md)

Pinned Frappe v16.61.0 and Emerald returned the same two one-row pages
for a regular DocType with interleaved owners. The owner-only account saw
Alpha then Charlie, with the restricted field removed. The unrestricted
account saw Alpha then Bravo, including the restricted field. The Emerald
test also checked denial for a user without list access.

The comparison covers scalar projections, an explicit name order, ownership,
field permission levels and pagination. Desk uses a creation-descending
default with name as a stable tiebreaker. Custom default sorts, shares,
linked user permissions, query hooks, and general filters remain open.
Replay the comparison with `EMERALD_LIST_ORACLE` set to the saved capture
and `EMERALD_M3_TEST_DSN` set to a disposable PostgreSQL database.
