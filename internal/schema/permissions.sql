-- Preserve grants from the original permission preview.
ALTER TABLE IF EXISTS emerald_role_member RENAME TO "tabHas Role";
ALTER TABLE IF EXISTS emerald_custom_docperm RENAME TO "tabCustom DocPerm";

CREATE TABLE IF NOT EXISTS "tabHas Role" (
    actor text NOT NULL,
    role text NOT NULL,
    PRIMARY KEY (actor, role)
);

CREATE TABLE IF NOT EXISTS "tabUser Permission" (
    "user" text NOT NULL,
    "allow" text NOT NULL,
    for_value text NOT NULL,
    applicable_for text NOT NULL DEFAULT '',
    PRIMARY KEY ("user", "allow", applicable_for, for_value)
);

CREATE TABLE IF NOT EXISTS "tabCustom DocPerm" (
    doctype text PRIMARY KEY,
    rules jsonb NOT NULL
);
