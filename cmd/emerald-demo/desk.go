package main

import (
	"net/http"

	"emerald/internal/desk"
)

func (browser *demoBrowserSessions) mountDesk(mux *http.ServeMux) {
	serve := func(w http.ResponseWriter, r *http.Request) {
		if browser.checkHost(w, r) {
			desk.Serve(w, r)
		}
	}
	mux.HandleFunc("GET /desk", serve)
	mux.HandleFunc("GET /desk/assets/", serve)
}
