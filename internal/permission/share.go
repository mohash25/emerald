package permission

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"emerald/internal/core"
	"emerald/internal/database/postgres"
	"emerald/internal/document"
)

// DocShare represents a stored share for a named document.
type DocShare struct {
	Doctype       string `json:"doctype"`
	Name          string `json:"name"`
	User          string `json:"user"`
	ShareDoctype  string `json:"share_doctype"`
	ShareName     string `json:"share_name"`
	Read          int    `json:"read"`
	Write         int    `json:"write"`
	Share         int    `json:"share"`
	Submit        int    `json:"submit"`
	Everyone      int    `json:"everyone"`
	NotifyByEmail int    `json:"notify_by_email"`
	Owner         string `json:"owner"`
	ModifiedBy    string `json:"modified_by"`
	Creation      string `json:"creation"`
	Modified      string `json:"modified"`
	Docstatus     int    `json:"docstatus"`
	Idx           int    `json:"idx"`
}

func (engine *Engine) hasRecordRead(ctx context.Context, tx *sql.Tx, actor string, doc document.Document, grant rights) (bool, error) {
	doctype, _ := doc["doctype"].(string)
	owner, _ := doc["owner"].(string)
	if (recordGrant{grant.read, grant.readAll}).permits(actor, owner) {
		restrictions, err := engine.restrictions(ctx, tx, actor, doctype, "")
		if err != nil || restrictions.Allows(doc) {
			return err == nil, err
		}
	}
	return hasShare(ctx, tx, actor, doc, false)
}

func hasShare(ctx context.Context, tx *sql.Tx, actor string, doc document.Document, write bool) (bool, error) {
	doctype, _ := doc["doctype"].(string)
	name, _ := doc["name"].(string)
	var allowed bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM "tabDocShare"
		  WHERE "user" = $1 AND share_doctype = $2 AND share_name = $3
		    AND "read" = 1 AND everyone = 0 AND (NOT $4 OR "write" = 1))
	`, actor, doctype, name, write).Scan(&allowed)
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

func (engine *Engine) canShare(ctx context.Context, tx *sql.Tx, actor string, doc document.Document, grant rights) (bool, error) {
	doctype, _ := doc["doctype"].(string)
	owner, _ := doc["owner"].(string)
	if !grant.share.permits(actor, owner) {
		return false, nil
	}
	restrictions, err := engine.restrictions(ctx, tx, actor, doctype, "")
	return restrictions.Allows(doc), err
}

// DocumentShareInfo carries the sharing portion of a Desk document's info.
// The role permissions and stored shares are separate, as in Frappe Desk.
type DocumentShareInfo struct {
	Doctype     string           `json:"doctype"`
	Name        string           `json:"name"`
	Permissions map[string]int   `json:"permissions"`
	Shared      []map[string]any `json:"shared"`
}

// SharedUsers returns the full DocShare rows when the actor can read the record.
func (engine *Engine) SharedUsers(ctx context.Context, actor, doctype, name string) ([]map[string]any, error) {
	info, err := engine.documentShareInfo(ctx, actor, doctype, name, false)
	return info.Shared, err
}

// ShareInfo returns the form permissions and shares in a single snapshot.
func (engine *Engine) ShareInfo(ctx context.Context, actor, doctype, name string) (DocumentShareInfo, error) {
	return engine.documentShareInfo(ctx, actor, doctype, name, true)
}

func (engine *Engine) documentShareInfo(ctx context.Context, actor, doctype, name string, forDesk bool) (DocumentShareInfo, error) {
	info := DocumentShareInfo{Doctype: doctype, Name: name, Shared: []map[string]any{}}
	if !validIdentity(actor) {
		return info, ErrDenied
	}
	if !validIdentity(doctype) || !validIdentity(name) || core.IsPermissionDocType(doctype) {
		return info, ErrInvalid
	}
	tx, err := engine.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return info, err
	}
	defer tx.Rollback()
	doc, err := document.GetDocInTransaction(ctx, tx, doctype, name, false)
	if err != nil {
		return info, err
	}
	grant, err := engine.resolve(ctx, tx, actor, doctype)
	if err != nil {
		return info, err
	}
	readable, err := engine.hasRecordRead(ctx, tx, actor, doc, grant)
	if err != nil {
		return info, err
	}
	if !readable {
		if forDesk {
			return info, document.ErrPermissionDenied
		}
		return info, nil
	}
	if forDesk {
		restrictions, err := engine.restrictions(ctx, tx, actor, doctype, "")
		if err != nil {
			return info, err
		}
		owner, _ := doc["owner"].(string)
		info.Permissions = map[string]int{"read": 0, "write": 0, "share": 0, "delete": 0}
		if restrictions.Allows(doc) {
			for action, rule := range map[string]recordGrant{
				"read": {grant.read, grant.readAll}, "write": grant.write,
				"share": grant.share, "delete": grant.delete,
			} {
				if rule.permits(actor, owner) {
					info.Permissions[action] = 1
				}
			}
		}
	}
	info.Shared, err = postgres.QueryRows(ctx, tx, "DocShare", `
		SELECT * FROM "tabDocShare" WHERE share_doctype = $1 AND share_name = $2 AND everyone = 0
		ORDER BY creation DESC, name
	`, doctype, name)
	if err != nil {
		return info, err
	}
	for _, share := range info.Shared {
		for _, field := range []string{"creation", "modified"} {
			if value, ok := share[field].(time.Time); ok {
				share[field] = value.Format(shareTimestamp)
			}
		}
	}
	return info, tx.Commit()
}

const shareTimestamp = "2006-01-02 15:04:05.999999"

const shareColumns = `name, "user", share_doctype, share_name, "read", "write", "share", submit, everyone,
	notify_by_email, owner, modified_by, creation, modified, docstatus, idx`

func scanShare(row interface{ Scan(...any) error }) (*DocShare, error) {
	share := DocShare{Doctype: "DocShare"}
	var creation, modified time.Time
	if err := row.Scan(&share.Name, &share.User, &share.ShareDoctype, &share.ShareName, &share.Read, &share.Write,
		&share.Share, &share.Submit, &share.Everyone, &share.NotifyByEmail, &share.Owner, &share.ModifiedBy,
		&creation, &modified, &share.Docstatus, &share.Idx); err != nil {
		return nil, err
	}
	share.Creation = creation.Format(shareTimestamp)
	share.Modified = modified.Format(shareTimestamp)
	return &share, nil
}

// AddShare adds or replaces an individual share with Read and optional Write.
func (engine *Engine) AddShare(ctx context.Context, actor, doctype, name, user string, write bool) (*DocShare, error) {
	return engine.changeShare(ctx, actor, doctype, name, user, "add", write)
}

// SetSharePermission changes one permission on an individual share.
func (engine *Engine) SetSharePermission(ctx context.Context, actor, doctype, name, user, permission string, allowed bool) (*DocShare, error) {
	if permission != "read" && permission != "write" {
		return nil, ErrInvalid
	}
	return engine.changeShare(ctx, actor, doctype, name, user, permission, allowed)
}

func (engine *Engine) changeShare(ctx context.Context, actor, doctype, name, user, action string, value bool) (*DocShare, error) {
	if !validIdentity(actor) {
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
	grant, err := engine.resolve(ctx, tx, actor, doctype)
	if err != nil {
		return nil, err
	}
	canShare, err := engine.canShare(ctx, tx, actor, doc, grant)
	if err != nil {
		return nil, err
	}
	if !canShare {
		return nil, ErrDenied
	}

	existing, err := scanShare(tx.QueryRowContext(ctx, `SELECT `+shareColumns+
		` FROM "tabDocShare" WHERE share_doctype = $1 AND share_name = $2 AND "user" = $3 AND everyone = 0`,
		doctype, name, user))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	// Creating a DocShare always checks Read, including when set_permission
	// grants Write and there is no share yet.
	if action == "add" || (value && (action == "read" || existing == nil)) {
		readable, err := engine.hasRecordRead(ctx, tx, actor, doc, grant)
		if err != nil {
			return nil, err
		}
		if !readable {
			return nil, ErrDenied
		}
	}
	if value && (action == "add" || action == "write") {
		write, err := engine.recordWriteAccess(ctx, tx, actor, doc, grant)
		if err != nil {
			return nil, err
		}
		if !write.Allowed {
			return nil, ErrDenied
		}
	}
	if action == "add" || value {
		restrictions, err := engine.restrictions(ctx, tx, actor, "User", "")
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
	return saveShare(ctx, tx, actor, doctype, name, user, action, value, existing)
}

func saveShare(ctx context.Context, tx *sql.Tx, actor, doctype, name, user, action string, value bool, existing *DocShare) (*DocShare, error) {
	if (action == "read" && !value) || (existing == nil && action == "write" && !value) {
		if existing != nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM "tabDocShare" WHERE name = $1`, existing.Name); err != nil {
				return nil, err
			}
		}
		return nil, tx.Commit()
	}
	write := 0
	if value && (action == "add" || action == "write") {
		write = 1
	}
	if existing != nil {
		if action == "read" {
			write = existing.Write
		}
		saved, err := scanShare(tx.QueryRowContext(ctx, `
			UPDATE "tabDocShare" SET "write" = $1, modified_by = $2, modified = clock_timestamp() AT TIME ZONE 'UTC'
			WHERE name = $3 RETURNING `+shareColumns, write, actor, existing.Name))
		if err != nil {
			return nil, err
		}
		return saved, tx.Commit()
	}
	for range 3 {
		saved, err := scanShare(tx.QueryRowContext(ctx, `
			INSERT INTO "tabDocShare" (name, "user", share_doctype, share_name, "read", "write", notify_by_email,
			    owner, modified_by, creation, modified)
			VALUES ($1, $2, $3, $4, 1, $5, 1, $6, $6,
			    CURRENT_TIMESTAMP AT TIME ZONE 'UTC', CURRENT_TIMESTAMP AT TIME ZONE 'UTC')
			ON CONFLICT (name) DO NOTHING RETURNING `+shareColumns, document.NewHashName(), user, doctype, name, write, actor))
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return saved, tx.Commit()
	}
	return nil, errors.New("could not allocate DocShare name")
}
