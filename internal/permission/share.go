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

// DocShare represents a stored share for a named document. User is nil for
// an Everyone share. ShareDoctype and ShareName identify the target document.
type DocShare struct {
	Doctype       string  `json:"doctype"`
	Name          string  `json:"name"`
	User          *string `json:"user"`
	ShareDoctype  string  `json:"share_doctype"`
	ShareName     string  `json:"share_name"`
	Read          int     `json:"read"`
	Write         int     `json:"write"`
	Share         int     `json:"share"`
	Submit        int     `json:"submit"`
	Everyone      int     `json:"everyone"`
	NotifyByEmail int     `json:"notify_by_email"`
	Owner         string  `json:"owner"`
	ModifiedBy    string  `json:"modified_by"`
	Creation      string  `json:"creation"`
	Modified      string  `json:"modified"`
	Docstatus     int     `json:"docstatus"`
	Idx           int     `json:"idx"`
}

// hasRecordRead applies ownership and User Permissions to the role grant,
// then looks for a share if that path does not permit reading this record.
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

// hasShare checks Read or Write on this exact document for an authenticated
// actor. Its caller has already resolved the actor on the transaction's site.
func hasShare(ctx context.Context, tx *sql.Tx, actor string, doc document.Document, write bool) (bool, error) {
	doctype, _ := doc["doctype"].(string)
	name, _ := doc["name"].(string)
	var allowed bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM "tabDocShare"
		  WHERE share_doctype = $2 AND share_name = $3
		    AND ("user" = $1 OR everyone = 1) AND "read" = 1 AND (NOT $4 OR "write" = 1))
	`, actor, doctype, name, write).Scan(&allowed)
	return allowed, err
}

// sharedNames supplies the readable document names used by list and Link
// policies before pagination. A personal grant and an Everyone grant can
// refer to the same document, so the query returns each name once.
func sharedNames(ctx context.Context, tx *sql.Tx, actor, doctype string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT share_name FROM "tabDocShare"
		WHERE share_doctype = $2 AND ("user" = $1 OR everyone = 1) AND "read" = 1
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

// canShare checks whether the actor may manage grants for this document.
// Granting Read or Write also requires the corresponding record permission.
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

// documentShareInfo loads the share rows and the optional Desk role decisions
// from the same database snapshot.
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
		// Frappe denies form info for an unreadable record. Its share list
		// returns an empty array for that record.
		if forDesk {
			return info, document.ErrPermissionDenied
		}
		return info, nil
	}
	if forDesk {
		// Desk receives role decisions and share rows separately. This lets
		// it apply the share that matches the signed-in actor.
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
		SELECT * FROM "tabDocShare" WHERE share_doctype = $1 AND share_name = $2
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

// scanShare decodes the share row returned by a lookup or mutation and
// formats its timestamps for the Frappe method response.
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

// ShareTarget identifies an individual user or the document's Everyone share.
// For Everyone, a supplied User is only used for recipient access validation.
type ShareTarget struct {
	User     string
	Everyone bool
}

// AddShare sets both rights on the selected share. Read is enabled and write
// determines whether the share also grants Write.
func (engine *Engine) AddShare(ctx context.Context, actor, doctype, name string, target ShareTarget, write bool) (*DocShare, error) {
	return engine.changeShare(ctx, actor, doctype, name, target, "add", write)
}

// SetSharePermission changes one right on the selected share. Clearing Read
// removes the row because Write depends on it.
func (engine *Engine) SetSharePermission(ctx context.Context, actor, doctype, name string, target ShareTarget, permission string, allowed bool) (*DocShare, error) {
	if permission != "read" && permission != "write" {
		return nil, ErrInvalid
	}
	return engine.changeShare(ctx, actor, doctype, name, target, permission, allowed)
}

// changeShare authorizes the requested change on the engine's site and
// passes it to saveShare. For add, value controls Write. For read and write,
// value enables or clears the named right.
func (engine *Engine) changeShare(ctx context.Context, actor, doctype, name string, target ShareTarget, action string, value bool) (*DocShare, error) {
	if !validIdentity(actor) {
		return nil, ErrDenied
	}
	if !validIdentity(doctype) || !validIdentity(name) || (!target.Everyone && !validIdentity(target.User)) || core.IsPermissionDocType(doctype) {
		return nil, ErrInvalid
	}
	tx, err := engine.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Lock the target before looking up the share. Concurrent grants and
	// revocations for the same record then see the preceding committed change.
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

	// Choose the Everyone row or the named user's row. They can coexist.
	existing, err := scanShare(tx.QueryRowContext(ctx, `SELECT `+shareColumns+
		` FROM "tabDocShare" WHERE share_doctype = $1 AND share_name = $2
			AND (($4 AND everyone = 1) OR (NOT $4 AND everyone = 0 AND "user" = $3))`,
		doctype, name, target.User, target.Everyone))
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
	if (action == "add" || value) && target.User != "" {
		// Frappe checks User Permissions when a recipient is supplied. An
		// individual share also needs an existing User record for its Link.
		restrictions, err := engine.restrictions(ctx, tx, actor, "User", "")
		if err != nil {
			return nil, err
		}
		if !restrictions.Allows(document.Document{"name": target.User}) {
			return nil, document.ErrInvalidLink
		}
		if !target.Everyone {
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM "tabUser" WHERE name = $1)`, target.User).Scan(&exists); err != nil {
				return nil, err
			}
			if !exists {
				return nil, document.ErrInvalidLink
			}
		}
	}
	return saveShare(ctx, tx, actor, doctype, name, target, action, value, existing)
}

// saveShare applies the DocShare lifecycle and commits after authorization
// with the target record still locked.
func saveShare(ctx context.Context, tx *sql.Tx, actor, doctype, name string, target ShareTarget, action string, value bool, existing *DocShare) (*DocShare, error) {
	// Revoking Read removes the selected share and its Write right. Revoking
	// Write on an absent share succeeds without creating a row.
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
		// Enabling Read on an existing share preserves its Write setting.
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
	var user any = target.User
	everyone := 0
	// The Everyone share has a SQL NULL recipient, matching Core DocShare.
	if target.Everyone {
		user, everyone = nil, 1
	}
	// Retry a hash-name collision while keeping the document locked.
	for range 3 {
		saved, err := scanShare(tx.QueryRowContext(ctx, `
			INSERT INTO "tabDocShare" (name, "user", share_doctype, share_name, "read", "write", notify_by_email,
			    owner, modified_by, creation, modified, everyone)
			VALUES ($1, $2, $3, $4, 1, $5, 1, $6, $6,
			    CURRENT_TIMESTAMP AT TIME ZONE 'UTC', CURRENT_TIMESTAMP AT TIME ZONE 'UTC', $7)
			ON CONFLICT (name) DO NOTHING RETURNING `+shareColumns, document.NewHashName(), user, doctype, name, write, actor, everyone))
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
