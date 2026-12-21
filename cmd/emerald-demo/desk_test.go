package main

import (
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestDeskAssets verifies the embedded Desk entry page and the assets it references.
func TestDeskAssets(t *testing.T) {
	browser := &demoBrowserSessions{site: "127.0.0.1"}
	router := browser.routes(http.NotFoundHandler())
	for _, tc := range []struct {
		path, mediaType, content string
	}{
		{"/desk", "text/html", "<title>Emerald Desk</title>"},
		{"/desk/assets/desk.css", "text/css", ".workspace"},
		{"/desk/assets/desk.js", "text/javascript", "function start"},
		{"/desk/assets/doctype/editor.js", "text/javascript", "function openDocTypeEditor"},
		{"/desk/assets/form/record.js", "text/javascript", "function openForm"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+tc.path, nil))
			mediaType, _, err := mime.ParseMediaType(response.Header().Get("Content-Type"))
			if response.Code != http.StatusOK || err != nil || mediaType != tc.mediaType ||
				!strings.Contains(response.Body.String(), tc.content) {
				t.Fatalf("asset HTTP %d with media type %q (%v)", response.Code, mediaType, err)
			}

			denied := httptest.NewRecorder()
			router.ServeHTTP(denied, httptest.NewRequest(http.MethodGet, "http://unknown.test"+tc.path, nil))
			if denied.Code != http.StatusNotFound || strings.Contains(denied.Body.String(), tc.content) {
				t.Fatalf("unknown host received HTTP %d", denied.Code)
			}
		})
	}
}
