package schema

import "context"

// BootstrapSiteUsers installs Frappe's reserved users for the managed site.
// Reopening the site preserves an existing administrator credential.
func (syncer *Synchronizer) BootstrapSiteUsers(ctx context.Context, administratorHash string) error {
	tx, err := syncer.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO "tabUser" (name, email, first_name, full_name, user_type, enabled)
		VALUES ('Administrator', 'admin@example.test', 'Administrator', 'Administrator', 'System User', 1),
		       ('Guest', 'guest@example.test', 'Guest', 'Guest', 'Website User', 1)
		ON CONFLICT (name) DO NOTHING
	`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO "__Auth" (doctype, name, fieldname, password, encrypted)
		VALUES ('User', 'Administrator', 'password', $1, 0)
		ON CONFLICT (doctype, name, fieldname) DO NOTHING
	`, administratorHash); err != nil {
		return err
	}
	return tx.Commit()
}
