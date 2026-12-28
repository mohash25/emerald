# Gate 1. Identity and authorization

[Roadmap](../PLAN.md) · [Current handoff](../STATUS.md)

Complete site-scoped users, roles and sessions. Build effective role rules and the Desk permission admin flow. Cover read/select and queries first, then writes, ownership, field levels, User Permissions, shares, and permission revocation on realtime delivery.

## End-to-end acceptance

An administrator grants and revokes access in Desk. The same persisted rules govern document and list APIs, Link results, field visibility, writes and socket delivery. Compare denied and cross-site cases.

## Gate 1 System Settings and authentication policies

The pinned [System Settings observations](../compatibility/document/singles.md#system-settings-single-and-authentication-policies)
establish the need for scalar Single storage before policy consumers.
Gate 1 stays active through these steps. For the login tracker, start with
[default behavior](../compatibility/auth/login.md) and
[the site limit](../compatibility/auth/login-attempts.md).

1. **Single DocType storage and loading.** Extend trusted definition sync
   and installation for scalar Singles. Store the source and effective
   metadata including issingle, skip per-type DDL, and initialize absent
   settings from metadata defaults in the site's shared tabSingles.
   Reject unsupported combinations and changes between regular and Single
   storage. Do not overwrite saved values on repeat sync. Branch inside
   the existing document loader and locked loader. Load field/value rows
   by bound DocType, restore typed fields and canonical name, and fall
   back to new-document defaults when empty. Use the same permission
   engine and field filtering for exposed reads. Keep list, creation,
   deletion and updates unavailable until their contracts are supported.
   Test two fresh databases, a second Single, a missing row set, repeat
   sync, typed defaults, aliases, denied reads, field filtering, locked
   reads and regular document regressions. Use the native System Settings
   scalar observations as the comparison. No settings-specific repository.
2. **Single saves and System Settings administration.** Trace and replay
   Desk form loading and saving before exposing the UI. Use the ordinary
   form, controller hooks, permissions and transaction. Open a Single
   directly without a list. Follow update_single for atomic replacement
   and preserve fields outside the edited subset. Include the required
   locale fields and the password policy toggle alongside expiry, score,
   failure threshold and delay. Compare System Manager and denied actors,
   invalid saves, concurrent edits, rollback and isolation. Verify the
   actual Desk flow in a browser.
3. **Policy consumers.** Bind settings to the selected site. Follow the
   source owners for cached reads, invalidation, login attempts, password
   scoring and session expiry. Replay custom and default settings across
   workers and sites. Before coding, extend observations to User password
   acceptance, cache eviction and active sessions after an expiry change.
   Preserve the approved PostgreSQL session revocation guarantee.

   Review each item separately. The first two follow the direct document
   read in Frappe's login tracker. They need no new settings cache.

   - **3a. Login attempt limit.** Change only how the tracker obtains
     `allow_consecutive_login_attempts`. Hold the delay at its default.
     Compare the native failure sequence at limits 1, 0 and the default
     across two sites. Confirm the limit in isolation before coding since
     the earlier probe also changed the delay.
   - **3b. Retry delay.** Hold the limit fixed and verify when another
     attempt becomes possible after changing `allow_login_after_fail`.
   - **3c. Settings cache consistency.** Verify request reuse and fresh
     reads after a committed save across workers. Keep invalidation with
     any shared cache it protects. Check rollback and site isolation.
   - **3d. Password policy toggle.** Verify User password acceptance with
     the policy enabled and disabled at the default score.
   - **3e. Minimum score.** Hold the policy enabled and vary only the score.
   - **3f. New sessions.** Compare initial cookie and stored session expiry.
   - **3g. Existing sessions.** Compare resume after an expiry change on
     a cache hit and after eviction. Retain the revocation guarantee.

**Future setup wizard.** Move the initial time zone choice to site setup
as in Frappe's setup_wizard.py. Then remove the temporary first-save
exception from the System Settings form. Keep existing site values intact
and verify read-only behavior on both new and configured sites.
