# Single saves and System Settings in Desk

[Evidence index](../../COMPATIBILITY.md)

**Architecture.** In the pinned v16 source, `desk/form/load.py` checks
read access and filters the loaded document. `desk/form/save.py` calls
`doc.save()` and filters the result. The resource update in `api/v1.py`
merges supplied values into the locked document. In `model/document.py`,
`_save` checks permission and freshness before `update_single` replaces
that DocType's rows. Emerald uses its existing form metadata, resource
API and `document.Reader.Update`. The locked loader takes the site's
DocType row lock before selecting the value rows for update. This keeps
competing writers serialized even when a save replaces every value row.

Managed setup installs the ten locale and authentication fields and the
Language Link target through schema sync. The Core controller owns expiry
and score validation, following `SystemSettings.validate`. Desk supplies
the zone choices and resets the score on re-enabling the policy, following
`system_settings.js`. This slice excludes unrelated settings and policy
consumers. No login, password or idle timeout behavior changes on save.

**Approved temporary setup difference.** Frappe's setup wizard sets the
required time zone and the form marks it read-only. Emerald has no setup
wizard yet. The user authorized a temporary choice in Desk while the value
is empty. After the first save it is read-only. Retire this exception when
[site setup](../../gates/01-identity-and-authorization.md#gate-1-system-settings-and-authentication-policies)
owns the initial value.

**Native behavior.** The isolated two-site probe called `getdoc` and
`savedocs`. A System Manager could load and save. An actor without access
received 403 PermissionError on both operations. Missing required locale
values produced 417 MandatoryError in the fresh installation probe.
Expiry `00:00` produced 417 ValidationError without a persisted change.
Saving `02:15` succeeded and a stale save returned 417 TimestampMismatchError.
Administrator saw the change while the second site retained `170:00`.
Disabling password policy cleared the score. The probe restored the
original settings. Local captures are `desk.json` and `fresh.json` under
`.cache/reference/settings-probe/`.

**Emerald replay.** Fresh managed sites matched the native statuses, error
types and five authentication values above through the resource API.
Two concurrent updates with one timestamp produced one success and one
stale error. A rejected Language Link preserved the saved version. The
locked-read replay blocked a direct competing update. Chrome exercised
navigation, score toggling, saving and reopening, initial locale selection,
the subsequent read-only time zone and regular list and new-record routes.

The pinned Language catalog and all 438 zone names matched. Native
`desk/search.py` and Emerald's permission-filtered Link search both
returned English (en), then Svenska (sv), for `en`, with identical values,
labels and descriptions. The PostgreSQL test also denies suggestions
without target list access. Local evidence is in
`.cache/reference/settings-probe/link-display.json` and
`.cache/single-desk/{check,labels,race}.log`.
