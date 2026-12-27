package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"

	"emerald/internal/api"
	"emerald/internal/auth"
	"emerald/internal/document"
	"emerald/internal/session"
)

const (
	demoSessionCookie = "sid"
	demoCSRFHeader    = "X-Frappe-CSRF-Token"
)

type demoBrowserSessions struct {
	site          string
	token         string
	readerToken   string
	administrator string
	store         *session.Store
	logins        *auth.LoginManager
}

// requestGrantState carries the resolved grant from authentication to response completion.
type requestGrantState struct {
	grant *session.Grant
	stale bool
}
type grantContextKey struct{}

// routes installs the demo login, logout, session identity, and Desk routes before delegating framework requests.
func (browser *demoBrowserSessions) routes(handler http.Handler) http.Handler {
	mux := http.NewServeMux()
	origins := http.NewCrossOriginProtection()
	origins.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeSessionJSON(w, http.StatusBadRequest, map[string]string{"exc_type": "CSRFTokenError"})
	}))
	mux.Handle("POST /api/method/login", origins.Handler(http.HandlerFunc(browser.login)))
	mux.Handle("GET /api/method/frappe.auth.get_logged_user", browser.refreshAfterSuccess(http.HandlerFunc(browser.loggedUser)))
	mux.HandleFunc("POST /api/method/logout", browser.logout)
	browser.mountDesk(mux)
	mux.Handle("/", browser.refreshAfterSuccess(handler))
	return mux
}

// refreshAfterSuccess renews an active browser session after a successful framework response.
func (browser *demoBrowserSessions) refreshAfterSuccess(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions || r.URL.Path == api.RealtimeAuthorizePath || r.Header.Get("Authorization") != "" {
			handler.ServeHTTP(w, r)
			return
		}
		id := sessionID(r)
		if id == "" || id == "Guest" {
			handler.ServeHTTP(w, r)
			return
		}
		state := &requestGrantState{}
		ctx := context.WithValue(r.Context(), grantContextKey{}, state)
		writer := &sessionResponseWriter{ResponseWriter: w, id: id, store: browser.store, state: state, secure: r.TLS != nil, managed: browser.logins != nil}
		handler.ServeHTTP(writer, r.WithContext(ctx))
		// Persist only after dispatch succeeds; the cookie is set at WriteHeader before headers are sent.
		if writer.status >= 200 && writer.status < 300 && state.grant != nil && state.grant.Refresh {
			_, _ = browser.store.Refresh(r.Context(), id, *state.grant)
		}
	})
}

// sessionResponseWriter records the response status before forwarding it.
type sessionResponseWriter struct {
	http.ResponseWriter
	status          int
	id              string
	store           *session.Store
	state           *requestGrantState
	secure, managed bool
}

// WriteHeader records the first status written by the wrapped handler.
func (writer *sessionResponseWriter) WriteHeader(status int) {
	if writer.status != 0 {
		return
	}
	writer.status = status
	if writer.managed && (writer.state.stale || writer.state.grant != nil && status >= 200 && status < 300) {
		value := writer.id
		if writer.state.stale {
			value = "Guest"
		}
		http.SetCookie(writer.ResponseWriter, &http.Cookie{Name: demoSessionCookie, Value: value, Path: "/", MaxAge: int(writer.store.Lifetime().Seconds()), HttpOnly: true, Secure: writer.secure, SameSite: http.SameSiteLaxMode})
	}
	writer.ResponseWriter.WriteHeader(status)
}

// Write records the implicit 200 response before forwarding its body.
func (writer *sessionResponseWriter) Write(body []byte) (int, error) {
	if writer.status == 0 {
		writer.WriteHeader(http.StatusOK)
	}
	return writer.ResponseWriter.Write(body)
}

// authenticate checks the router's site binding before resolving a bearer token or browser session.
func (browser *demoBrowserSessions) authenticate(r *http.Request, site string) (string, error) {
	if site != browser.site {
		return "", api.ErrUnknownSite
	}
	grant, err := browser.requestGrant(r)
	if browser.logins != nil && errors.Is(err, api.ErrSessionExpired) && strings.HasPrefix(r.URL.Path, "/api/resource/") {
		// A stale Frappe cookie becomes Guest for resource authorization.
		return "", document.ErrPermissionDenied
	}
	return grant.Actor, err
}

// requestGrant resolves a trusted actor and validates CSRF for cookie-authenticated mutations.
func (browser *demoBrowserSessions) requestGrant(r *http.Request) (session.Grant, error) {
	state, _ := r.Context().Value(grantContextKey{}).(*requestGrantState)
	if supplied := r.Header.Get("Authorization"); supplied != "" {
		if browser.logins == nil && subtle.ConstantTimeCompare([]byte(supplied), []byte("Bearer "+browser.token)) == 1 {
			return session.Grant{Actor: browser.administrator}, nil
		}
		if browser.readerToken != "" && subtle.ConstantTimeCompare([]byte(supplied), []byte("Bearer "+browser.readerToken)) == 1 {
			return session.Grant{Actor: demoReader}, nil
		}
		return session.Grant{}, api.ErrUnauthenticated
	}
	id := sessionID(r)
	if id == "" || id == "Guest" {
		return session.Grant{}, api.ErrUnauthenticated
	}
	grant, err := browser.store.Lookup(r.Context(), id)
	if errors.Is(err, session.ErrNotFound) {
		if state != nil {
			state.stale = true
		}
		return session.Grant{}, api.ErrSessionExpired
	}
	if err != nil {
		return session.Grant{}, err
	}
	if err := checkSessionCSRF(r, grant); err != nil {
		return session.Grant{}, err
	}
	if state != nil {
		state.grant = &grant
	}
	return grant, nil
}

// login validates the demo credentials, rotates the session, and issues the browser cookie and CSRF token.
func (browser *demoBrowserSessions) login(w http.ResponseWriter, r *http.Request) {
	if !browser.checkHost(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	user, password, err := loginCredentials(r)
	if err != nil {
		writeSessionJSON(w, http.StatusBadRequest, map[string]string{"exc_type": "ValidationError"})
		return
	}
	id, grant, fullName, err := browser.startSession(r, user, password)
	if errors.Is(err, auth.ErrLoginLocked) {
		writeSessionJSON(w, http.StatusInternalServerError, map[string]string{"exc_type": "SecurityException"})
		return
	}
	if errors.Is(err, auth.ErrLoginDenied) {
		writeSessionJSON(w, http.StatusUnauthorized, map[string]string{"exc_type": "AuthenticationError"})
		return
	}

	if err != nil {
		writeSessionStoreError(w)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: demoSessionCookie, Value: id, Path: "/", Expires: grant.ExpiresAt,
		MaxAge:   int(browser.store.Lifetime().Seconds()),
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode,
	})
	w.Header().Set(demoCSRFHeader, grant.CSRFToken)
	homePage := "desk"
	if browser.logins != nil {
		homePage = "/desk"
	}
	writeSessionJSON(w, http.StatusOK, map[string]string{
		"message": "Logged In", "home_page": homePage, "full_name": fullName,
	})
}

// startSession authenticates managed logins or the legacy loopback test fixtures.
func (browser *demoBrowserSessions) startSession(r *http.Request, user, password string) (string, session.Grant, string, error) {
	if browser.logins != nil {
		return browser.logins.Login(r.Context(), user, password, sessionID(r), r.RemoteAddr)
	}
	token := browser.token
	if user == demoReader {
		token = browser.readerToken
	}
	if token == "" || (user != demoActor && user != demoReader) ||
		subtle.ConstantTimeCompare([]byte(password), []byte(token)) != 1 {
		return "", session.Grant{}, "", auth.ErrLoginDenied
	}
	id, grant, err := browser.store.Start(r.Context(), user, sessionID(r))
	return id, grant, "Emerald Demo", err
}

// loggedUser returns the signed-in actor and refreshes the browser's copy of the CSRF token.
func (browser *demoBrowserSessions) loggedUser(w http.ResponseWriter, r *http.Request) {
	if !browser.checkHost(w, r) {
		return
	}
	grant, err := browser.requestGrant(r)
	switch {
	case errors.Is(err, api.ErrSessionExpired):
		writeSessionJSON(w, http.StatusUnauthorized, map[string]string{"exc_type": "SessionExpired"})
		return
	case errors.Is(err, api.ErrUnauthenticated):
		writeSessionJSON(w, http.StatusForbidden, map[string]string{"exc_type": "PermissionError"})
		return
	case err != nil:
		writeSessionStoreError(w)
		return
	}
	if grant.CSRFToken != "" {
		// Desk uses this header to resume a session after a page reload.
		w.Header().Set(demoCSRFHeader, grant.CSRFToken)
	}
	writeSessionJSON(w, http.StatusOK, map[string]string{"message": grant.Actor})
}

// logout validates the active session when present, revokes it, and expires the browser cookie.
func (browser *demoBrowserSessions) logout(w http.ResponseWriter, r *http.Request) {
	if !browser.checkHost(w, r) {
		return
	}
	id := sessionID(r)
	grant, err := browser.store.Lookup(r.Context(), id)
	if err != nil && !errors.Is(err, session.ErrNotFound) {
		writeSessionStoreError(w)
		return
	}
	if err == nil {
		// Clearing a valid session is a state change, including when a
		// bearer credential is also present.
		if err := checkSessionCSRF(r, grant); err != nil {
			writeSessionJSON(w, http.StatusBadRequest, map[string]string{"exc_type": "CSRFTokenError"})
			return
		}
		if err := browser.store.End(r.Context(), id); err != nil {
			writeSessionStoreError(w)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: demoSessionCookie, Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode,
	})
	writeSessionJSON(w, http.StatusOK, map[string]string{
		"message": "No App", "home_page": "/login", "full_name": "Guest",
	})
}

// checkHost rejects a hostname outside the loopback site's demo configuration.
func (browser *demoBrowserSessions) checkHost(w http.ResponseWriter, r *http.Request) bool {
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if strings.TrimSuffix(strings.ToLower(host), ".") != browser.site {
		writeSessionJSON(w, http.StatusNotFound, map[string]string{"exc_type": "DoesNotExistError"})
		return false
	}
	return true
}

// loginCredentials decodes the Frappe user and password arguments from JSON or form data.
func loginCredentials(r *http.Request) (user, password string, err error) {
	contentType, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	if contentType == "application/json" {
		var input struct {
			User     string `json:"usr"`
			Password string `json:"pwd"`
		}
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&input); err != nil {
			return "", "", err
		}
		var extra json.RawMessage
		if decoder.Decode(&extra) != io.EOF {
			return "", "", errors.New("invalid login body")
		}
		return input.User, input.Password, nil
	}
	if err := r.ParseForm(); err != nil {
		return "", "", err
	}
	return r.PostForm.Get("usr"), r.PostForm.Get("pwd"), nil
}

// sessionID returns the browser session cookie value when present.
func sessionID(r *http.Request) string {
	cookie, err := r.Cookie(demoSessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// checkSessionCSRF checks the session's token on requests that can change state.
func checkSessionCSRF(r *http.Request, grant session.Grant) error {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(demoCSRFHeader)), []byte(grant.CSRFToken)) != 1 {
		return api.ErrCSRFToken
	}
	return nil
}

// writeSessionStoreError reports an internal failure without exposing session storage details.
func writeSessionStoreError(w http.ResponseWriter) {
	writeSessionJSON(w, http.StatusInternalServerError, map[string]string{"exc_type": "InternalServerError"})
}

// writeSessionJSON writes the public browser-session response with caching disabled.
func writeSessionJSON(w http.ResponseWriter, status int, body map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
