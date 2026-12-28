// Package auth authenticates site users and starts their browser sessions.
package auth

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"strings"

	"emerald/internal/document"
	"emerald/internal/session"
)

// ErrLoginDenied reports a rejected credential without disclosing account state.
var ErrLoginDenied = errors.New("invalid login credentials")

// ErrLoginLocked reports an account or source address blocked by repeated failures.
var ErrLoginLocked = errors.New("login temporarily blocked")

// MaxPasswordBytes bounds password input before it reaches the credential store.
const MaxPasswordBytes = 512

// LoginManager resolves User credentials and the browser session on one site.
type LoginManager struct {
	db        *sql.DB
	sessions  *session.Store
	dummyHash string
	attempts  *LoginAttemptTracker
}

// SetLoginAttemptTracker enables site-bound Redis lockout tracking.
func (manager *LoginManager) SetLoginAttemptTracker(tracker *LoginAttemptTracker) {
	manager.attempts = tracker
}

// NewLoginManager binds credential and session operations to the site's database.
func NewLoginManager(db *sql.DB, sessions *session.Store) (*LoginManager, error) {
	if db == nil || sessions == nil || !sessions.BoundTo(db) {
		return nil, errors.New("login and session databases must match")
	}
	dummy, err := HashPassword("unavailable account")
	if err != nil {
		return nil, err
	}
	return &LoginManager{db: db, sessions: sessions, dummyHash: dummy}, nil
}

// loginAttemptLimit releases the site's read transaction before password or Redis work.
func (manager *LoginManager) loginAttemptLimit(ctx context.Context) (int64, error) {
	if manager.attempts == nil {
		return 0, nil
	}
	tx, err := manager.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	settings, err := document.GetDocInTransaction(ctx, tx, "System Settings", "System Settings", false)
	if err != nil {
		return 0, err
	}
	limit, ok := settings["allow_consecutive_login_attempts"].(int64)
	if !ok {
		return 0, errors.New("invalid System Settings login attempt limit")
	}
	return limit, nil
}

// Login verifies a password, then locks and rechecks the User before issuing a session.
func (manager *LoginManager) Login(ctx context.Context, user, password, previousID string, remoteAddress ...string) (string, session.Grant, string, error) {
	var empty session.Grant
	address := ""
	if len(remoteAddress) > 0 {
		address = normalizeRemoteAddress(remoteAddress[0])
	}
	if user == "" || user == "Guest" || len(user) > 140 || password == "" || len(password) > MaxPasswordBytes {
		return "", empty, "", ErrLoginDenied
	}
	limit, err := manager.loginAttemptLimit(ctx)
	if err != nil {
		return "", empty, "", err
	}
	var hash string
	err = manager.db.QueryRowContext(ctx, `
		SELECT password FROM "__Auth" WHERE doctype = 'User'
		AND name = $1 AND fieldname = 'password' AND encrypted = 0
	`, user).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		matchesPassword(password, manager.dummyHash)
		var known bool
		if queryErr := manager.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM "tabUser" WHERE name = $1)`, user).Scan(&known); queryErr != nil {
			return "", empty, "", queryErr
		}
		account := ""
		if known {
			account = user
		}
		return manager.loginFailure(ctx, address, account, limit)
	}
	if err != nil {
		return "", empty, "", err
	}
	if !matchesPassword(password, hash) {
		return manager.loginFailure(ctx, address, user, limit)
	}
	tx, err := manager.db.BeginTx(ctx, nil)
	if err != nil {
		return "", empty, "", err
	}
	defer tx.Rollback()
	var enabled bool
	var fullName, userType string
	err = tx.QueryRowContext(ctx, `
		SELECT enabled = 1, COALESCE(full_name, name), COALESCE(user_type, '')
		FROM "tabUser" WHERE name = $1 FOR UPDATE
	`, user).Scan(&enabled, &fullName, &userType)
	if errors.Is(err, sql.ErrNoRows) {
		return manager.loginFailure(ctx, address, user, limit)
	}
	if err != nil {
		return "", empty, "", err
	}
	if !enabled || userType != "System User" {
		return manager.loginFailure(ctx, address, user, limit)
	}
	var unchanged bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM "__Auth" WHERE doctype = 'User' AND name = $1
		AND fieldname = 'password' AND encrypted = 0 AND password = $2)
	`, user, hash).Scan(&unchanged); err != nil {
		return "", empty, "", err
	}
	if !unchanged {
		return manager.loginFailure(ctx, address, user, limit)
	}
	blocked, err := manager.attempts.apply(ctx, address, user, false, limit)
	if err != nil {
		return "", empty, "", err
	}
	if blocked {
		return "", empty, "", ErrLoginLocked
	}
	id, grant, pruned, err := manager.sessions.StartInTransaction(ctx, tx, user, previousID)
	if err != nil {
		return "", empty, "", err
	}
	if err := tx.Commit(); err != nil {
		return "", empty, "", err
	}
	manager.sessions.PublishStarted(ctx, id, pruned, grant)
	return id, grant, fullName, nil
}

// loginFailure records independently applicable address and verified-account failures.
func (manager *LoginManager) loginFailure(ctx context.Context, address, account string, limit int64) (string, session.Grant, string, error) {
	var empty session.Grant
	blocked, err := manager.attempts.apply(ctx, address, account, true, limit)
	if err != nil {
		return "", empty, "", err
	}
	if blocked {
		return "", empty, "", ErrLoginLocked
	}
	return "", empty, "", ErrLoginDenied
}

func normalizeRemoteAddress(value string) string {
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}
	return strings.Trim(value, "[]")
}
