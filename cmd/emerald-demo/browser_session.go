package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"

	"emerald/internal/api"
	"emerald/internal/session"
)

const (
	demoSessionCookie = "sid"
	demoCSRFHeader    = "X-Frappe-CSRF-Token"
)

type demoBrowserSessions struct {
	site        string
	token       string
	readerToken string
	store       *session.Store
}

func (browser *demoBrowserSessions) routes(handler http.Handler) http.Handler {
	mux := http.NewServeMux()
	origins := http.NewCrossOriginProtection()
	origins.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeSessionJSON(w, http.StatusBadRequest, map[string]string{"exc_type": "CSRFTokenError"})
	}))
	mux.Handle("POST /api/method/login", origins.Handler(http.HandlerFunc(browser.login)))
	mux.HandleFunc("GET /api/method/frappe.auth.get_logged_user", browser.loggedUser)
	mux.HandleFunc("POST /api/method/logout", browser.logout)
	browser.mountDesk(mux)
	mux.Handle("/", handler)
	return mux
}

func (browser *demoBrowserSessions) authenticate(r *http.Request, site string) (string, error) {
	grant, err := browser.requestGrant(r, site)
	return grant.Actor, err
}

func (browser *demoBrowserSessions) requestGrant(r *http.Request, site string) (session.Grant, error) {
	if site != browser.site {
		return session.Grant{}, api.ErrUnknownSite
	}
	if supplied := r.Header.Get("Authorization"); supplied != "" {
		if subtle.ConstantTimeCompare([]byte(supplied), []byte("Bearer "+browser.token)) == 1 {
			return session.Grant{Actor: demoActor}, nil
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
	grant, err := browser.store.Lookup(r.Context(), site, id)
	if errors.Is(err, session.ErrNotFound) {
		return session.Grant{}, api.ErrSessionExpired
	}
	if err != nil {
		return session.Grant{}, err
	}
	if err := checkSessionCSRF(r, grant); err != nil {
		return session.Grant{}, err
	}
	return grant, nil
}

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
	token := browser.token
	if user == demoReader {
		token = browser.readerToken
	}
	if token == "" || (user != demoActor && user != demoReader) ||
		subtle.ConstantTimeCompare([]byte(password), []byte(token)) != 1 {
		writeSessionJSON(w, http.StatusUnauthorized, map[string]string{"exc_type": "AuthenticationError"})
		return
	}

	id, grant, err := browser.store.Start(r.Context(), browser.site, user, sessionID(r))
	if err != nil {
		writeSessionStoreError(w)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: demoSessionCookie, Value: id, Path: "/", Expires: grant.ExpiresAt,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode,
	})
	w.Header().Set(demoCSRFHeader, grant.CSRFToken)
	writeSessionJSON(w, http.StatusOK, map[string]string{
		"message": "Logged In", "home_page": "desk", "full_name": "Emerald Demo",
	})
}

func (browser *demoBrowserSessions) loggedUser(w http.ResponseWriter, r *http.Request) {
	if !browser.checkHost(w, r) {
		return
	}
	grant, err := browser.requestGrant(r, browser.site)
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

func (browser *demoBrowserSessions) logout(w http.ResponseWriter, r *http.Request) {
	if !browser.checkHost(w, r) {
		return
	}
	id := sessionID(r)
	grant, err := browser.store.Lookup(r.Context(), browser.site, id)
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
		if err := browser.store.End(r.Context(), browser.site, id); err != nil {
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

func sessionID(r *http.Request) string {
	cookie, err := r.Cookie(demoSessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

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

func writeSessionStoreError(w http.ResponseWriter) {
	writeSessionJSON(w, http.StatusInternalServerError, map[string]string{"exc_type": "InternalServerError"})
}

func writeSessionJSON(w http.ResponseWriter, status int, body map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
