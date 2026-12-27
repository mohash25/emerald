// Package user implements the Core User controller on the regular document save path.
package user

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/mail"
	"slices"
	"strings"

	"emerald/internal/auth"
	"emerald/internal/document"
	"emerald/internal/permission"
	"emerald/internal/session"

	"golang.org/x/net/html"
)

// Controller owns account fields, role normalization, and disable side effects.
type Controller struct {
	Permissions *permission.Engine
	Sessions    *session.Store
}

// DocType identifies the controller's Core document.
func (Controller) DocType() string { return "User" }

// PrepareSave applies User validation and keeps the initial password outside the document.
func (controller Controller) PrepareSave(ctx context.Context, tx *sql.Tx, current document.Document, levels []int, input map[string]json.RawMessage) (document.SaveHooks, error) {
	var name string
	var password string
	if raw, supplied := input["send_welcome_email"]; supplied {
		switch string(raw) {
		case "0", "false":
			delete(input, "send_welcome_email")
		default:
			return document.SaveHooks{}, document.ErrUnsupportedDocType
		}
	}
	if raw := input["new_password"]; len(raw) != 0 {
		if err := json.Unmarshal(raw, &password); err != nil {
			return document.SaveHooks{}, document.ErrInvalidRequest
		}
		delete(input, "new_password")
	}
	if password != "" && (!slices.Contains(levels, 1) || current != nil) {
		return document.SaveHooks{}, document.ErrWritePermissionDenied
	}
	if len(password) > auth.MaxPasswordBytes {
		return document.SaveHooks{}, document.ErrValidation
	}

	if current == nil {
		if err := json.Unmarshal(input["email"], &name); err != nil {
			return document.SaveHooks{}, document.ErrMandatoryField
		}
		name = strings.ToLower(strings.TrimSpace(name))
		address, err := mail.ParseAddress(name)
		if err != nil || address.Address != name || len(name) > 140 {
			return document.SaveHooks{}, document.ErrValidation
		}
		input["email"], _ = json.Marshal(name)
	} else {
		name, _ = current["name"].(string)
		delete(input, "email")
	}

	if raw := input["first_name"]; len(raw) != 0 {
		var firstName string
		if err := json.Unmarshal(raw, &firstName); err != nil {
			return document.SaveHooks{}, document.ErrInvalidRequest
		}
		firstName = plainName(firstName)
		input["first_name"], _ = json.Marshal(firstName)
	}
	if password != "" {
		var firstName, email string
		_ = json.Unmarshal(input["first_name"], &firstName)
		_ = json.Unmarshal(input["email"], &email)
		if !auth.PasswordMeetsRequirements(password, firstName, email) {
			return document.SaveHooks{}, document.ErrPasswordRequirements
		}
	}
	// These values are derived by the controller, never by the request.
	delete(input, "full_name")
	delete(input, "user_type")
	if err := normalizeRoles(ctx, tx, name, input); err != nil {
		return document.SaveHooks{}, err
	}
	var passwordHash string
	if password != "" {
		var err error
		passwordHash, err = auth.HashPassword(password)
		if err != nil {
			return document.SaveHooks{}, err
		}
	}

	var revoked []string
	return document.SaveHooks{
		Name: name,
		AfterSave: func(doc document.Document) error {
			return controller.afterSave(ctx, tx, name, current, doc, passwordHash, &revoked)
		},
		AfterCommit: func() {
			controller.Permissions.EvictUser(ctx, name)
			if controller.Sessions != nil {
				controller.Sessions.PublishRevoked(ctx, revoked)
			}
		},
	}, nil
}

// plainName removes markup from a stored display name.
func plainName(value string) string {
	tokens := html.NewTokenizer(strings.NewReader(value))
	var text strings.Builder
	for {
		switch tokens.Next() {
		case html.TextToken:
			text.Write(tokens.Text())
		case html.ErrorToken:
			if tokens.Err() == io.EOF {
				return strings.TrimSpace(text.String())
			}
			return ""
		}
	}
}

// normalizeRoles drops duplicate, disabled, and empty role rows before child persistence.
func normalizeRoles(ctx context.Context, tx *sql.Tx, name string, input map[string]json.RawMessage) error {
	raw, ok := input["roles"]
	if !ok {
		return nil
	}
	if name == "Guest" {
		delete(input, "roles")
		return nil
	}
	var roles []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &roles); err != nil {
		return document.ErrInvalidRequest
	}
	stored := make([]map[string]json.RawMessage, 0, len(roles))
	seen := map[string]bool{}
	for _, row := range roles {
		var role string
		if value := row["role"]; len(value) != 0 {
			if err := json.Unmarshal(value, &role); err != nil {
				return document.ErrInvalidRequest
			}
		}
		if role == "" || seen[role] {
			continue
		}
		var disabled bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM "tabRole" WHERE name = $1 AND disabled = 1)
		`, role).Scan(&disabled); err != nil {
			return err
		}
		if !disabled {
			stored = append(stored, row)
			seen[role] = true
		}
	}
	input["roles"], _ = json.Marshal(stored)
	return nil
}

// afterSave completes the credential, User and session writes before the shared commit.
func (controller Controller) afterSave(ctx context.Context, tx *sql.Tx, name string, current, saved document.Document, passwordHash string, revoked *[]string) error {
	enabled := fmt.Sprint(saved["enabled"]) == "1"
	if !enabled && (name == "Administrator" || name == "Guest") {
		return document.ErrValidation
	}
	userType := "Website User"
	if name == "Administrator" {
		userType = "System User"
	} else if name != "Guest" {
		var hasDeskRole bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM "tabHas Role" membership
				JOIN "tabRole" role ON role.name = membership.role
				WHERE membership.parent = $1 AND membership.parenttype = 'User'
				  AND membership.parentfield = 'roles' AND role.desk_access = 1 AND role.disabled = 0
			)
		`, name).Scan(&hasDeskRole); err != nil {
			return err
		}
		if hasDeskRole {
			userType = "System User"
		}
	}
	fullName := saved["first_name"]
	if _, err := tx.ExecContext(ctx, `UPDATE "tabUser" SET full_name = $2, user_type = $3 WHERE name = $1`,
		name, fullName, userType); err != nil {
		return err
	}
	saved["full_name"], saved["user_type"] = fullName, userType
	if passwordHash != "" {
		if err := auth.InsertPassword(ctx, tx, name, passwordHash); err != nil {
			return err
		}
	}
	if !enabled || (current != nil && current["user_type"] != userType) {
		fields, err := session.RevokeUser(ctx, tx, name)
		if err != nil {
			return err
		}
		if revoked != nil {
			*revoked = fields
		}
	}
	return controller.Permissions.ReviseUser(ctx, tx, name)
}
