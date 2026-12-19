package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"emerald/internal/document"
)

const (
	RealtimeSitePath      = "/api/method/emerald.desk.realtime_site"
	RealtimeAuthorizePath = "/api/method/emerald.realtime.authorize"
)

// NewRealtimeHandler exposes the site namespace to Desk and authorizes
// subscriptions and deliveries for the registered realtime service.
func NewRealtimeHandler(resolve ResolveDocumentRequest) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if scope.Realtime == nil {
			http.NotFound(w, r)
			return
		}
		if strings.TrimSpace(scope.Actor) == "" || scope.Actor == "Guest" {
			writeResourceError(w, ErrUnauthenticated)
			return
		}
		reply := map[string]any{"message": scope.Site}
		if r.URL.Path == RealtimeAuthorizePath {
			if !scope.Realtime.Trusted(r) {
				writeResourceError(w, document.ErrPermissionDenied)
				return
			}
			query := r.URL.Query()
			if query.Has("doctype") || query.Has("name") {
				doc, err := scope.Reader.Read(r.Context(), scope.Site, scope.Actor, query.Get("doctype"), query.Get("name"))
				if err != nil {
					writeResourceError(w, err)
					return
				}
				reply["modified"] = doc["modified"]
			}
		}
		body, err := json.Marshal(reply)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
}
