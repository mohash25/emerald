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

// loginAttemptSettings carries both System Settings values used by Redis lockout.
type loginAttemptSettings struct {
	limit int64
	delay int64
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

// loginAttemptSettings releases the site's read transaction before password or Redis work.
func (manager *LoginManager) loginAttemptSettings(ctx context.Context) (loginAttemptSettings, error) {
	if manager.attempts == nil {
		return loginAttemptSettings{}, nil
	}
	tx, err := manager.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return loginAttemptSettings{}, err
	}
	defer tx.Rollback()
	settings, err := document.GetDocInTransaction(ctx, tx, "System Settings", "System Settings", false)
	if err != nil {
		return loginAttemptSettings{}, err
	}
	limit, ok := settings["allow_consecutive_login_attempts"].(int64)
	delay, delayOK := settings["allow_login_after_fail"].(int64)
	if !ok || !delayOK {
		return loginAttemptSettings{}, errors.New("invalid System Settings login attempt values")
	}
	return loginAttemptSettings{limit: limit, delay: delay}, nil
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
	settings, err := manager.loginAttemptSettings(ctx)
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
		return manager.loginFailure(ctx, address, account, settings)
	}
	if err != nil {
		return "", empty, "", err
	}
	if !matchesPassword(password, hash) {
		return manager.loginFailure(ctx, address, user, settings)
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
		return manager.loginFailure(ctx, address, user, settings)
	}
	if err != nil {
		return "", empty, "", err
	}
	if !enabled || userType != "System User" {
		return manager.loginFailure(ctx, address, user, settings)
	}
	var unchanged bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM "__Auth" WHERE doctype = 'User' AND name = $1
		AND fieldname = 'password' AND encrypted = 0 AND password = $2)
	`, user, hash).Scan(&unchanged); err != nil {
		return "", empty, "", err
	}
	if !unchanged {
		return manager.loginFailure(ctx, address, user, settings)
	}
	blocked, err := manager.attempts.apply(ctx, address, user, false, settings)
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
func (manager *LoginManager) loginFailure(ctx context.Context, address, account string, settings loginAttemptSettings) (string, session.Grant, string, error) {
	var empty session.Grant
	blocked, err := manager.attempts.apply(ctx, address, account, true, settings)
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
