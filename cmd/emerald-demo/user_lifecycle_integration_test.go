package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"emerald/internal/api"
	"emerald/internal/cache"
	"github.com/redis/go-redis/v9"
)

const lifecyclePassword = "fixture-password-only:4xa6-N0i8A8KTs"
const lifecycleUser = "reader-lifecycle@example.test"
const lifecycleRole = "Lifecycle Reader"
const lifecycleRecord = "/api/resource/Lifecycle%20Record/"

type lifecycleResult struct {
	Status int
	Error  string
	Data   map[string]any
	Cookie string
	CSRF   string
}

// TestUserLifecycleOracle exercises managed User writes and browser login on two fresh sites.
func TestUserLifecycleOracle(t *testing.T) {
	first, second, capture := os.Getenv("EMERALD_USER_LIFECYCLE_DSN"), os.Getenv("EMERALD_USER_LIFECYCLE_SITE_B_DSN"), os.Getenv("EMERALD_USER_LIFECYCLE_ORACLE")
	if first == "" || second == "" || capture == "" {
		t.Skip("set the two disposable User lifecycle databases and native oracle capture")
	}
	type outcome struct {
		Status int    `json:"status"`
		Error  string `json:"error"`
	}
	var native struct {
		AfterDisable  []struct{ Record, Identity outcome } `json:"after_disable"`
		DisabledLogin outcome                              `json:"disabled_login"`
		FailedDisable struct{ Save outcome }               `json:"failed_disable"`
		Unauthorized  outcome                              `json:"unauthorized_admin_write"`
		Protection    struct {
			AdministratorCannotBeDisabled outcome `json:"administrator_cannot_be_disabled"`
		}
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &native); err != nil || len(native.AfterDisable) != 2 {
		t.Fatalf("invalid native capture: %v", err)
	}
	expect := func(result lifecycleResult, want outcome) {
		t.Helper()
		if result.Status != want.Status || result.Error != want.Error {
			t.Fatalf("result HTTP %d %q, want %d %q", result.Status, result.Error, want.Status, want.Error)
		}
	}

	var redisCache *redis.Client
	if redisURL := os.Getenv("EMERALD_CACHE_TEST_REDIS_URL"); redisURL != "" {
		redisCache, err = cache.Open(redisURL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { redisCache.Close() })
	}
	firstSite, firstAdmin, firstRecord := seedLifecycleSite(t, first, "lifecycle-a.test", redisCache)
	secondSite, _, secondRecord := seedLifecycleSite(t, second, "lifecycle-b.test", redisCache)
	userPath := "/api/resource/User/" + lifecycleUser
	managerName := "manager-lifecycle@example.test"
	expect(firstSite("POST", "/api/resource/User", firstAdmin, userDraft(managerName, "System Manager")), outcome{Status: 200})
	manager := firstSite("POST", "/api/method/login", lifecycleResult{}, loginDraft(managerName))
	expect(manager, outcome{Status: 200})
	expect(firstSite("GET", "/api/resource/User/Administrator", manager, nil), native.Unauthorized)
	expect(firstSite("PUT", "/api/resource/User/Administrator", firstAdmin, map[string]any{"enabled": 0}), native.Protection.AdministratorCannotBeDisabled)
	expect(firstSite("GET", api.FormMetadataPath+"?doctype=User", manager, nil), outcome{Status: 200})
	expect(firstSite("GET", api.FormDocInfoPath+"?doctype=User&name="+lifecycleUser, manager, nil), outcome{Status: 200})

	firstSession := firstSite("POST", "/api/method/login", lifecycleResult{}, loginDraft(lifecycleUser))
	anotherSession := firstSite("POST", "/api/method/login", lifecycleResult{}, loginDraft(lifecycleUser))
	otherSiteSession := secondSite("POST", "/api/method/login", lifecycleResult{}, loginDraft(lifecycleUser))
	for _, result := range []lifecycleResult{firstSession, anotherSession, otherSiteSession} {
		expect(result, outcome{Status: 200})
		if result.Cookie == "" || result.CSRF == "" {
			t.Fatal("missing managed session cookie or CSRF token")
		}
	}
	if firstSession.Cookie == anotherSession.Cookie {
		t.Fatal("independent logins produced the same session")
	}

	expect(firstSite("GET", firstRecord, firstSession, nil), outcome{Status: 200})
	expect(secondSite("GET", secondRecord, otherSiteSession, nil), outcome{Status: 200})
	expect(firstSite("PUT", "/api/resource/User/Administrator", firstSession, map[string]any{"enabled": 0}), native.Unauthorized)

	// A User save changes a warm role entry while the other Desk role keeps the session active.
	expect(firstSite("PUT", userPath, manager, map[string]any{"roles": []any{map[string]string{"role": "Lifecycle Desk"}}}), outcome{Status: 200})
	expect(firstSite("GET", firstRecord, firstSession, nil), native.AfterDisable[0].Record)
	restored := firstSite("PUT", userPath, manager, map[string]any{"roles": []any{map[string]string{"role": lifecycleRole}}})
	expect(restored, outcome{Status: 200})
	expect(firstSite("GET", firstRecord, firstSession, nil), outcome{Status: 200})

	// Approved departure from native early logout. A failed save preserves the session.
	expect(firstSite("PUT", userPath, manager, map[string]any{"enabled": 0, "first_name": ""}), native.FailedDisable.Save)
	expect(firstSite("GET", firstRecord, firstSession, nil), outcome{Status: 200})

	concurrent := make(chan lifecycleResult, 1)
	go func() {
		concurrent <- firstSite("POST", "/api/method/login", lifecycleResult{}, loginDraft(lifecycleUser))
	}()
	expect(firstSite("PUT", userPath, manager, map[string]any{"enabled": 0}), outcome{Status: 200})
	racingLogin := <-concurrent
	if racingLogin.Status == http.StatusOK {
		expect(firstSite("GET", firstRecord, racingLogin, nil), native.AfterDisable[0].Record)
	} else {
		expect(racingLogin, native.DisabledLogin)
	}

	for index, expired := range []lifecycleResult{firstSession, anotherSession} {
		expect(firstSite("GET", firstRecord, expired, nil), native.AfterDisable[index].Record)
		expect(firstSite("GET", "/api/method/frappe.auth.get_logged_user", expired, nil), native.AfterDisable[index].Identity)
	}
	expect(firstSite("POST", "/api/method/login", lifecycleResult{}, loginDraft(lifecycleUser)), native.DisabledLogin)
	expect(secondSite("GET", secondRecord, otherSiteSession, nil), outcome{Status: 200})
	expect(firstSite("PUT", userPath, manager, map[string]any{"enabled": 1}), outcome{Status: 200})
	expect(firstSite("GET", firstRecord, firstSession, nil), native.AfterDisable[0].Record)
	fresh := firstSite("POST", "/api/method/login", lifecycleResult{}, loginDraft(lifecycleUser))
	expect(fresh, outcome{Status: 200})
	expect(firstSite("GET", firstRecord, fresh, nil), outcome{Status: 200})
}

// seedLifecycleSite installs the same record and independent credentials on each site.
func seedLifecycleSite(t *testing.T, dsn, host string, redisCache *redis.Client) (func(string, string, lifecycleResult, any) lifecycleResult, lifecycleResult, string) {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	definition := []byte(`{"doctype":"DocType","name":"Lifecycle Record","fields":[{"fieldname":"title","fieldtype":"Data"}]}`)
	handler, err := buildSite(t.Context(), db, host, lifecyclePassword, "", true, nil, redisCache, definition)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path string, session lifecycleResult, payload any) lifecycleResult {
		body, _ := json.Marshal(payload)
		request := httptest.NewRequest(method, "http://"+host+path, bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		if session.Cookie != "" {
			request.Header.Set("Cookie", session.Cookie)
			request.Header.Set("X-Frappe-CSRF-Token", session.CSRF)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		result := lifecycleResult{Status: response.Code, CSRF: response.Header().Get("X-Frappe-CSRF-Token")}
		var decoded struct {
			Data  map[string]any
			Error string `json:"exc_type"`
		}
		// Metadata and realtime method responses use their own envelopes.
		_ = json.Unmarshal(response.Body.Bytes(), &decoded)
		if strings.Contains(response.Body.String(), lifecyclePassword) {
			t.Error("response disclosed the initial password")
		}
		result.Data, result.Error = decoded.Data, decoded.Error
		if cookies := response.Result().Cookies(); len(cookies) != 0 {
			result.Cookie = cookies[0].Name + "=" + cookies[0].Value
		}
		return result
	}
	admin := call("POST", "/api/method/login", lifecycleResult{}, loginDraft("Administrator"))
	if admin.Status != 200 {
		t.Fatalf("administrator login: %d %s", admin.Status, admin.Error)
	}
	settings := call("PUT", api.PermissionsPath, admin, map[string]any{
		"user": "Administrator", "role": lifecycleRole, "doctype": "Lifecycle Record", "read": true,
	})
	if settings.Status != 200 {
		t.Fatalf("install role grant: %d %s", settings.Status, settings.Error)
	}
	deskOnly := call("PUT", api.PermissionsPath, admin, map[string]any{
		"user": "Administrator", "role": "Lifecycle Desk", "doctype": "Lifecycle Record",
	})
	if deskOnly.Status != 200 {
		t.Fatalf("install role without record access: %d %s", deskOnly.Status, deskOnly.Error)
	}
	created := call("POST", "/api/resource/User", admin, userDraft(strings.ToUpper(lifecycleUser), lifecycleRole))
	if created.Status != 200 || created.Data["name"] != lifecycleUser || created.Data["user_type"] != "System User" || created.Data["enabled"] != float64(1) {
		t.Fatalf("create User: %d %s %v", created.Status, created.Error, created.Data)
	}
	if _, exposed := created.Data["new_password"]; exposed {
		t.Fatal("new_password was part of the User projection")
	}
	var passwordIsHashed bool
	if err := db.QueryRowContext(t.Context(), `
		SELECT password LIKE '$pbkdf2-sha256$%' AND password <> $2 AND encrypted = 0
		FROM "__Auth" WHERE doctype = 'User' AND name = $1 AND fieldname = 'password'
	`, lifecycleUser, lifecyclePassword).Scan(&passwordIsHashed); err != nil || !passwordIsHashed {
		t.Fatalf("initial password stored outside the User document needed a salted hash: %v", err)
	}
	record := call("POST", "/api/resource/Lifecycle%20Record", admin, map[string]string{"title": "Site record"})
	if record.Status != 200 {
		t.Fatalf("create record: %d %s", record.Status, record.Error)
	}
	return call, admin, lifecycleRecord + record.Data["name"].(string)
}

// userDraft gives a new managed user one existing Desk role.
func userDraft(email, role string) map[string]any {
	return map[string]any{"email": email, "first_name": "Lifecycle User", "roles": []any{
		map[string]string{"role": role}, map[string]string{"role": role},
	}, "new_password": lifecyclePassword, "send_welcome_email": 0}
}

// loginDraft sends an explicit password through the standard login method.
func loginDraft(user string) map[string]string {
	return map[string]string{"usr": user, "pwd": lifecyclePassword}
}
