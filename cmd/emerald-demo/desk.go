package main

import (
	"embed"
	"net/http"
)

// Desk ships with the demo binary. The browser only loads Emerald assets.
//
//go:embed desk/index.html desk/desk.css desk/desk.js
var deskFiles embed.FS

func (browser *demoBrowserSessions) mountDesk(mux *http.ServeMux) {
	for route, filename := range map[string]string{
		"GET /desk":                 "desk/index.html",
		"GET /desk/assets/desk.css": "desk/desk.css",
		"GET /desk/assets/desk.js":  "desk/desk.js",
	} {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			if !browser.checkHost(w, r) {
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Security-Policy",
				"default-src 'self'; base-uri 'none'; object-src 'none'; form-action 'self'; frame-ancestors 'none'")
			http.ServeFileFS(w, r, deskFiles, filename)
		})
	}
}
