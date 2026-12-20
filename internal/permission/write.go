package permission

import (
	"context"
	"database/sql"

	"emerald/internal/document"
)

// Create evaluates the DocType grant before a record exists.
func (engine *Engine) Create(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (document.CreateAccess, error) {
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	return document.CreateAccess{Allowed: grant.create, PermLevels: grant.writeLevels, DiscardRestrictedFields: true}, err
}

// Update evaluates Write using the saved owner in the caller's transaction.
func (engine *Engine) Update(ctx context.Context, tx *sql.Tx, site, actor string, doc document.Document) (document.UpdateAccess, error) {
	doctype, _ := doc["doctype"].(string)
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	owner, _ := doc["owner"].(string)
	return document.UpdateAccess{Allowed: grant.write.permits(actor, owner), PermLevels: grant.writeLevels, DiscardRestrictedNewFields: true}, err
}

// Delete evaluates Delete using the saved owner in the caller's transaction.
func (engine *Engine) Delete(ctx context.Context, tx *sql.Tx, site, actor string, doc document.Document) (bool, error) {
	doctype, _ := doc["doctype"].(string)
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	owner, _ := doc["owner"].(string)
	return grant.delete.permits(actor, owner), err
}
