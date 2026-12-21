package main

import (
	"net/http"

	"emerald/internal/desk"
)

// mountDesk exposes the embedded Desk entry page and browser assets for the configured site.
func (browser *demoBrowserSessions) mountDesk(mux *http.ServeMux) {
	// Apply the host check and Desk response headers before serving an embedded asset.
	serve := func(w http.ResponseWriter, r *http.Request) {
		if browser.checkHost(w, r) {
			desk.Serve(w, r)
		}
	}
	mux.HandleFunc("GET /desk", serve)
	mux.HandleFunc("GET /desk/assets/", serve)
}
