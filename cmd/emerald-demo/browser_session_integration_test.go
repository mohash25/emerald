package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

type browserObservation struct {
	Status    int    `json:"status"`
	Message   string `json:"message,omitempty"`
	ErrorType string `json:"exc_type,omitempty"`
	HomePage  string `json:"home_page,omitempty"`
	HTTPOnly  bool   `json:"sid_http_only,omitempty"`
	Path      string `json:"sid_path,omitempty"`
}

// checkBrowserSession exercises login, authenticated requests, CSRF, and logout through the demo router.
func checkBrowserSession(t *testing.T, ctx context.Context, router http.Handler, token string) {
	t.Helper()
	const loginPath = "/api/method/login"
	const actorPath = "/api/method/frappe.auth.get_logged_user"
	const logoutPath = "/api/method/logout"
	const resource = "/api/resource/Demo%20Note"

	// Build a browser-like request with the selected origin, session cookie, and CSRF token.
	request := func(method, path, form, origin, csrf string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequestWithContext(ctx, method, "http://127.0.0.1"+path, strings.NewReader(form))
		if path == loginPath {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else if form != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if csrf != "" {
			r.Header.Set(demoCSRFHeader, csrf)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	creds := url.Values{"usr": {demoActor}, "pwd": {token}}.Encode()
	badCreds := url.Values{"usr": {demoActor}, "pwd": {"bad demo password"}}.Encode()
	observed := make(map[string]browserObservation)
	observed["bad_login"] = browserResponse(t, request(http.MethodPost, loginPath, badCreds, "", "", nil))
	if observed["bad_login"] != (browserObservation{Status: 401, ErrorType: "AuthenticationError"}) {
		t.Fatalf("unexpected bad login outcome: %+v", observed["bad_login"])
	}
	crossOrigin := request(http.MethodPost, loginPath, creds, "http://different-origin.test", "", nil)
	if crossOrigin.Code != 400 || len(crossOrigin.Result().Cookies()) != 0 {
		t.Fatal("cross-origin login established a session")
	}

	loggedIn := request(http.MethodPost, loginPath, creds, "http://127.0.0.1", "", nil)
	if loggedIn.Code != 200 {
		t.Fatalf("login HTTP %d: %s", loggedIn.Code, loggedIn.Body)
	}
	var cookie *http.Cookie
	for _, candidate := range loggedIn.Result().Cookies() {
		if candidate.Name == demoSessionCookie {
			cookie = candidate
		}
	}
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode ||
		cookie.Path != "/" || cookie.Domain != "" || cookie.Value == "" {
		t.Fatal("login response lacks the expected session cookie attributes")
	}
	login := browserResponse(t, loggedIn)
	login.HTTPOnly, login.Path = cookie.HttpOnly, cookie.Path
	observed["login"] = login
	csrf := loggedIn.Header().Get(demoCSRFHeader)
	if csrf == "" {
		t.Fatal("missing session CSRF token")
	}

	actor := request(http.MethodGet, actorPath, "", "", "", cookie)
	observed["logged_user"] = browserResponse(t, actor)
	if observed["logged_user"] != (browserObservation{Status: 200, Message: demoActor}) ||
		actor.Header().Get(demoCSRFHeader) != csrf {
		t.Fatal("cookie did not restore the demo actor and session CSRF token")
	}
	meta := request(http.MethodGet, "/api/method/frappe.desk.form.load.getdoctype?doctype=Demo%20Note&with_parent=1", "", "", "", cookie)
	if meta.Code != http.StatusOK || !strings.Contains(meta.Body.String(), `"name":"Demo Note"`) {
		t.Fatalf("Desk metadata rejected the session: HTTP %d %s", meta.Code, meta.Body)
	}

	const payload = `{"subject":"Cookies and CSRF"}`
	observed["missing_csrf"] = browserResponse(t, request(http.MethodPost, resource, payload, "", "", cookie))
	wrong := browserResponse(t, request(http.MethodPost, resource, payload, "", "wrong", cookie))
	wantCSRFError := browserObservation{Status: 400, ErrorType: "CSRFTokenError"}
	if observed["missing_csrf"] != wantCSRFError || wrong != wantCSRFError {
		t.Fatal("cookie-authenticated write accepted a missing or incorrect token")
	}
	created := request(http.MethodPost, resource, payload, "", csrf, cookie)
	observed["valid_csrf"] = browserResponse(t, created)
	if created.Code != 200 || !strings.Contains(created.Body.String(), `"owner":"demo@example.test"`) {
		t.Fatalf("cookie-authenticated create HTTP %d: %s", created.Code, created.Body)
	}

	blockedLogout := browserResponse(t, request(http.MethodPost, logoutPath, "", "", "", cookie))
	if blockedLogout != wantCSRFError {
		t.Fatalf("logout without CSRF: %+v", blockedLogout)
	}
	logout := request(http.MethodPost, logoutPath, "", "", csrf, cookie)
	observed["logout"] = browserResponse(t, logout)
	if logout.Code != 200 || len(logout.Result().Cookies()) != 1 || logout.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal("logout did not expire the browser cookie")
	}
	revoked := browserResponse(t, request(http.MethodGet, actorPath, "", "", "", cookie))
	observed["logged_out"] = browserResponse(t, request(http.MethodGet, actorPath, "", "", "", nil))
	observed["post_logout_cookie"] = revoked
	if revoked != (browserObservation{Status: 401, ErrorType: "SessionExpired"}) || observed["logged_out"].Status != 403 {
		t.Fatal("logout left an authenticated session")
	}
	compareBrowserObservations(t, observed)
}

// browserResponse extracts the stable response fields used by the browser session comparison.
func browserResponse(t *testing.T, response *httptest.ResponseRecorder) browserObservation {
	t.Helper()
	var observed browserObservation
	if err := json.Unmarshal(response.Body.Bytes(), &observed); err != nil {
		t.Fatalf("decode HTTP %d: %v", response.Code, err)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("response HTTP %d is missing no-store", response.Code)
	}
	observed.Status = response.Code
	return observed
}

// compareBrowserObservations compares supported session outcomes with the saved native capture.
func compareBrowserObservations(t *testing.T, observed map[string]browserObservation) {
	t.Helper()
	path := os.Getenv("EMERALD_M5_SESSION_OBSERVATIONS")
	if path == "" {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var native struct {
		Commit      string             `json:"framework_commit"`
		Login       browserObservation `json:"login"`
		BadLogin    browserObservation `json:"bad_login"`
		LoggedUser  browserObservation `json:"logged_user"`
		MissingCSRF browserObservation `json:"missing_csrf"`
		ValidCSRF   browserObservation `json:"valid_csrf"`
		Logout      struct {
			Status int                `json:"status"`
			Body   browserObservation `json:"body"`
		} `json:"logout"`
		LoggedOut        browserObservation `json:"logged_out"`
		PostLogoutCookie browserObservation `json:"post_logout_cookie"`
	}
	if err := json.Unmarshal(raw, &native); err != nil {
		t.Fatal(err)
	}
	if native.Commit != "8b19f8c8e334b48e14ecee7231a1a98774c2ebd5" {
		t.Fatal("unexpected Frappe session comparison provenance")
	}
	native.Logout.Body.Status = native.Logout.Status
	observed["logged_user"] = browserObservation{Status: observed["logged_user"].Status, Message: "<actor>"}
	for name, want := range map[string]browserObservation{
		"login": native.Login, "bad_login": native.BadLogin, "logged_user": native.LoggedUser,
		"missing_csrf": native.MissingCSRF, "valid_csrf": native.ValidCSRF,
		"logout": native.Logout.Body, "logged_out": native.LoggedOut,
		"post_logout_cookie": native.PostLogoutCookie,
	} {
		if got := observed[name]; got != want {
			t.Errorf("%s: got %+v, pinned Frappe returned %+v", name, got, want)
		}
	}
}
