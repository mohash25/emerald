from pathlib import Path

import frappe

CACHE_KEY = "emerald_reference_probe"


# Install the deterministic fixture records for the current oracle site.
def apply():
    marker = frappe.local.site
    if not frappe.db.exists("Reference Probe", "shared"):
        frappe.get_doc(
            doctype="Reference Probe", probe_id="shared", marker=marker,
        ).insert()
    public = Path(frappe.get_site_path("public", "files"))
    public.mkdir(parents=True, exist_ok=True)
    (public / "reference-probe.txt").write_text(marker + "\n", encoding="utf-8")
    frappe.cache.set_value(CACHE_KEY, marker)
    frappe.db.commit()


# Expose the site's fixture marker used to verify cache isolation.
@frappe.whitelist()
def cache_marker():
    return frappe.cache.get_value(CACHE_KEY)
