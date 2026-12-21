package document

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"emerald/internal/metadata"
)

// ErrLinkedDocument means a stored Link prevents deletion.
var ErrLinkedDocument = errors.New("document is linked")

// DeletePolicy checks delete access against the locked current record.
type DeletePolicy func(ctx context.Context, tx *sql.Tx, site, actor string, doc Document) (bool, error)

// Delete removes a draft after checking delete access and returns its previous owner.
func (reader *Reader) Delete(ctx context.Context, site, actor, doctype, name string, policy DeletePolicy) (string, error) {
	if reader == nil || policy == nil {
		return "", ErrReaderUnavailable
	}
	if site != reader.site {
		return "", ErrSiteMismatch
	}
	if ctx == nil || strings.TrimSpace(actor) == "" || actor == "Guest" ||
		strings.TrimSpace(doctype) == "" || strings.TrimSpace(name) == "" {
		return "", ErrInvalidRequest
	}
	tx, err := reader.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	meta, current, err := loadLockedRecord(ctx, tx, doctype, name)
	if err != nil {
		return "", err
	}
	allowed, err := policy(ctx, tx, site, actor, current)
	if err != nil {
		return "", err
	}
	if !allowed {
		return "", ErrPermissionDenied
	}
	if fmt.Sprint(current["docstatus"]) != "0" || slices.ContainsFunc(meta.Fields, metadata.StoredField.IsTable) {
		return "", ErrUnsupportedDocType
	}

	// Link validation and naming-series cleanup require their own contracts.
	// Block deletion when the site has metadata that can point to this type.
	var hasLinks bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM "tabDocField" WHERE "parenttype" = 'DocType' AND "parentfield" = 'fields'
		AND (("fieldtype" = 'Dynamic Link' AND "parent" NOT IN ('User Permission', 'DocShare')) OR ("fieldtype" = 'Link' AND "options" = $1))
	)`, doctype).Scan(&hasLinks)
	if err != nil {
		return "", err
	}
	properties, err := metadata.LoadInsertProperties(ctx, tx, doctype)
	if err != nil {
		return "", err
	}
	if hasLinks || (properties.Autoname != "" && properties.Autoname != "hash") {
		return "", ErrUnsupportedDocType
	}

	// User Permission is a built-in Dynamic Link. Only an actual reference
	// to this record blocks deletion, as in Frappe's dynamic-link check.
	var userPermissionsInstalled, shareInstalled bool
	if err := tx.QueryRowContext(ctx, `SELECT to_regclass('"tabUser Permission"') IS NOT NULL, to_regclass('"tabDocShare"') IS NOT NULL`).Scan(&userPermissionsInstalled, &shareInstalled); err != nil {
		return "", err
	}
	if userPermissionsInstalled {
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM "tabUser Permission" WHERE "allow" = $1 AND for_value = $2)
		`, doctype, name).Scan(&hasLinks); err != nil {
			return "", err
		}
		if hasLinks {
			return "", ErrLinkedDocument
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM `+meta.Table+` WHERE "name" = $1`, name); err != nil {
		return "", err
	}
	// Frappe removes DocShare references when deleting the shared record.
	if shareInstalled {
		if _, err := tx.ExecContext(ctx, `DELETE FROM "tabDocShare" WHERE share_doctype = $1 AND share_name = $2`, doctype, name); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	owner, _ := current["owner"].(string)
	return owner, nil
}
