// Package desk serves Emerald's embedded browser UI.
package desk

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed web
var assets embed.FS

// Serve serves the Desk shell and its modules. The caller selects the site.
func Serve(w http.ResponseWriter, r *http.Request) {
	filename := "index.html"
	if r.URL.Path != "/desk" {
		filename = strings.TrimPrefix(r.URL.Path, "/desk/assets/")
		if !fs.ValidPath(filename) || (path.Ext(filename) != ".js" && path.Ext(filename) != ".css") {
			http.NotFound(w, r)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; base-uri 'none'; object-src 'none'; form-action 'self'; frame-ancestors 'none'")
	http.ServeFileFS(w, r, assets, "web/"+filename)
}
