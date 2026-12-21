package permission

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"emerald/internal/core"
	"emerald/internal/document"
)

// DocShare represents a stored read-only share for a named document.
type DocShare struct {
	Doctype      string `json:"doctype"`
	Name         string `json:"name"`
	User         string `json:"user"`
	ShareDoctype string `json:"share_doctype"`
	ShareName    string `json:"share_name"`
	Read         int    `json:"read"`
	Write        int    `json:"write"`
	Share        int    `json:"share"`
	Submit       int    `json:"submit"`
	Everyone     int    `json:"everyone"`
}

func (engine *Engine) hasRecordRead(ctx context.Context, tx *sql.Tx, site, actor string, doc document.Document, grant rights) (bool, error) {
	doctype, _ := doc["doctype"].(string)
	owner, _ := doc["owner"].(string)
	if (recordGrant{grant.read, grant.readAll}).permits(actor, owner) {
		restrictions, err := engine.restrictions(ctx, tx, site, actor, doctype, "")
		if err != nil || restrictions.Allows(doc) {
			return err == nil, err
		}
	}
	name, _ := doc["name"].(string)
	var allowed bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM "tabDocShare"
		  WHERE "user" = $1 AND share_doctype = $2 AND share_name = $3 AND "read" = 1 AND everyone = 0)
	`, actor, doctype, name).Scan(&allowed)
	return allowed, err
}

func sharedNames(ctx context.Context, tx *sql.Tx, actor, doctype string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT share_name FROM "tabDocShare"
		WHERE "user" = $1 AND share_doctype = $2 AND "read" = 1 AND everyone = 0
	`, actor, doctype)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		result = append(result, name)
	}
	return result, rows.Err()
}

func (engine *Engine) canShare(ctx context.Context, tx *sql.Tx, site, actor string, doc document.Document, grant rights) (bool, error) {
	doctype, _ := doc["doctype"].(string)
	owner, _ := doc["owner"].(string)
	if !grant.share.permits(actor, owner) {
		return false, nil
	}
	restrictions, err := engine.restrictions(ctx, tx, site, actor, doctype, "")
	return restrictions.Allows(doc), err
}

// Shares returns the shares on a record the actor can read. Desk also needs
// the actor's ability to administer them, computed in the same snapshot.
func (engine *Engine) Shares(ctx context.Context, site, actor, doctype, name string) ([]DocShare, bool, error) {
	if site != engine.site || !validIdentity(actor) {
		return nil, false, ErrDenied
	}
	if !validIdentity(doctype) || !validIdentity(name) || core.IsPermissionDocType(doctype) {
		return nil, false, ErrInvalid
	}
	tx, err := engine.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	doc, err := document.GetDocInTransaction(ctx, tx, doctype, name, false)
	if err != nil {
		return nil, false, err
	}
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	if err != nil {
		return nil, false, err
	}
	readable, err := engine.hasRecordRead(ctx, tx, site, actor, doc, grant)
	if err != nil || !readable {
		return []DocShare{}, false, err
	}
	canShare, err := engine.canShare(ctx, tx, site, actor, doc, grant)
	if err != nil {
		return nil, false, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+shareColumns+` FROM "tabDocShare"
		WHERE share_doctype = $1 AND share_name = $2 AND everyone = 0 ORDER BY "user"`, doctype, name)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	result := []DocShare{}
	for rows.Next() {
		share, err := scanShare(rows)
		if err != nil {
			return nil, false, err
		}
		result = append(result, *share)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	return result, canShare, tx.Commit()
}

const shareColumns = `name, "user", share_doctype, share_name, "read", "write", "share", submit, everyone`

func scanShare(row interface{ Scan(...any) error }) (*DocShare, error) {
	share := DocShare{Doctype: "DocShare"}
	err := row.Scan(&share.Name, &share.User, &share.ShareDoctype, &share.ShareName, &share.Read, &share.Write, &share.Share, &share.Submit, &share.Everyone)
	return &share, err
}

// SetReadShare adds or revokes one share. Like frappe.share, granting requires
// both Share and Read, while revocation requires Share on the saved document.
func (engine *Engine) SetReadShare(ctx context.Context, site, actor, doctype, name, user string, allowed bool) (*DocShare, error) {
	if site != engine.site || !validIdentity(actor) {
		return nil, ErrDenied
	}
	if !validIdentity(doctype) || !validIdentity(name) || !validIdentity(user) || core.IsPermissionDocType(doctype) {
		return nil, ErrInvalid
	}
	tx, err := engine.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	doc, err := document.GetDocInTransaction(ctx, tx, doctype, name, true)
	if err != nil {
		return nil, err
	}
	if fmt.Sprint(doc["docstatus"]) != "0" {
		return nil, document.ErrUnsupportedDocType
	}
	grant, err := engine.resolve(ctx, tx, site, actor, doctype)
	if err != nil {
		return nil, err
	}
	canShare, err := engine.canShare(ctx, tx, site, actor, doc, grant)
	if err != nil {
		return nil, err
	}
	if !canShare {
		return nil, ErrDenied
	}

	if allowed {
		readable, err := engine.hasRecordRead(ctx, tx, site, actor, doc, grant)
		if err != nil {
			return nil, err
		}
		if !readable {
			return nil, ErrDenied
		}
		restrictions, err := engine.restrictions(ctx, tx, site, actor, "User", "")
		if err != nil {
			return nil, err
		}
		var recipient string
		err = tx.QueryRowContext(ctx, `SELECT name FROM "tabUser" WHERE name = $1`, user).Scan(&recipient)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !restrictions.Allows(document.Document{"name": recipient})) {
			return nil, document.ErrInvalidLink
		}
		if err != nil {
			return nil, err
		}
	}
	return saveReadShare(ctx, tx, actor, doctype, name, user, allowed)
}

func saveReadShare(ctx context.Context, tx *sql.Tx, actor, doctype, name, user string, allowed bool) (*DocShare, error) {
	existing, err := scanShare(tx.QueryRowContext(ctx, `SELECT `+shareColumns+
		` FROM "tabDocShare" WHERE share_doctype = $1 AND share_name = $2 AND "user" = $3 AND everyone = 0`,
		doctype, name, user))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if !allowed {
		if err == nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM "tabDocShare" WHERE name = $1`, existing.Name); err != nil {
				return nil, err
			}
		}
		return nil, tx.Commit()
	}
	if err == nil {
		return existing, tx.Commit()
	}
	created, err := scanShare(tx.QueryRowContext(ctx, `
		INSERT INTO "tabDocShare" (name, "user", share_doctype, share_name, "read", notify_by_email,
		    owner, modified_by, creation, modified)
		VALUES (gen_random_uuid()::text, $1, $2, $3, 1, 0, $4, $4, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		RETURNING `+shareColumns, user, doctype, name, actor))
	if err != nil {
		return nil, err
	}
	return created, tx.Commit()
}
