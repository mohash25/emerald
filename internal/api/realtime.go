package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"emerald/internal/document"
	"emerald/internal/realtime"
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
			if query.Get("list") == "1" {
				access, err := scope.Reader.CheckListAccess(r.Context(), scope.Site, scope.Actor, query.Get("doctype"), scope.ListPolicy)
				if err != nil {
					writeResourceError(w, err)
					return
				}
				// The list event envelope cannot prove which restricted Links
				// were on a deleted record. Suppress those room subscriptions
				// and deliveries until authorization can evaluate the event.
				checkRecord := access.SharedOnly || len(access.SharedNames) > 0
				if len(access.Restrictions) > 0 && !checkRecord {
					writeResourceError(w, document.ErrPermissionDenied)
					return
				}
				if name := query.Get("name"); checkRecord && name != "" {
					_, err := scope.Reader.Read(r.Context(), scope.Site, scope.Actor, query.Get("doctype"), name)
					if err != nil && !errors.Is(err, document.ErrPermissionDenied) && !errors.Is(err, document.ErrNotFound) {
						writeResourceError(w, err)
						return
					}
					reply["deliver"] = err == nil
				}
				reply["actor"] = scope.Actor
				reply["owner_only"] = access.OwnerOnly && !checkRecord
			} else if query.Has("doctype") || query.Has("name") {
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

func publishListUpdate(ctx context.Context, scope DocumentRequest, doctype, name, owner string) {
	if scope.Realtime == nil || scope.ListPolicy == nil {
		return
	}
	update := realtime.ListUpdate{DocType: doctype, Name: name, User: scope.Actor}
	if err := scope.Realtime.PublishList(ctx, scope.Site, owner, update); err != nil {
		log.Printf("publish realtime list update: %v", err)
	}
}
