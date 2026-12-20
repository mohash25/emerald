package permission

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"emerald/internal/document"
	"emerald/internal/metadata"
)

// Read evaluates Read on the loaded record. Select alone permits queries.
func (engine *Engine) Read(ctx context.Context, tx *sql.Tx, site, actor string, doc document.Document) (document.ReadAccess, error) {
	doctype, _ := doc["doctype"].(string)
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	owner, _ := doc["owner"].(string)
	return document.ReadAccess{Allowed: grant.read && (grant.readAll || strings.EqualFold(owner, actor)), PermLevels: grant.readLevels}, err
}

// List applies Read or Select before paging and restricts Select-only projections.
func (engine *Engine) List(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (document.ListAccess, error) {
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	if err != nil || !grant.read && !grant.selectRecord {
		return document.ListAccess{}, err
	}
	if grant.read {
		return document.ListAccess{Allowed: true, OwnerOnly: !grant.readAll, PermLevels: grant.readLevels}, nil
	}
	fields, err := metadata.LoadSelectFieldNames(ctx, tx, doctype)
	return document.ListAccess{Allowed: true, OwnerOnly: !grant.selectAll, SelectFields: fields}, err
}

// Form authorizes metadata for DocTypes the actor can open, list, or create.
func (engine *Engine) Form(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (bool, error) {
	allowed, _, err := engine.FormFieldAccess(ctx, tx, site, actor, doctype)
	return allowed, err
}

// FormFieldAccess returns the actor's write levels in the form snapshot.
func (engine *Engine) FormFieldAccess(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (bool, []int, error) {
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil, metadata.ErrUnknownDocType
	}
	return grant.read || grant.selectRecord || grant.create, grant.writeLevels, err
}
