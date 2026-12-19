package api

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"

	"emerald/internal/document"
	"emerald/internal/realtime"
)

// NewResourceUpdateHandler serves PUT /api/resource/{doctype}/{name}.
func NewResourceUpdateHandler(resolve ResolveDocumentRequest) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/resource/{doctype}/{name...}", func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		name := strings.TrimSuffix(r.PathValue("name"), "/")
		if scope.UpdatePolicy == nil || name == "" {
			writeResourceError(w, document.ErrNotFound)
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		var input map[string]json.RawMessage
		var extra json.RawMessage
		if err := decoder.Decode(&input); err != nil || input == nil || decoder.Decode(&extra) != io.EOF {
			writeResourceError(w, document.ErrInvalidRequest)
			return
		}
		updated, err := scope.Reader.Update(r.Context(), scope.Site, scope.Actor, r.PathValue("doctype"), name, scope.UpdatePolicy, input)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if scope.Realtime != nil && !updated.Modified.IsZero() {
			event := realtime.DocumentUpdate{Site: scope.Site, DocType: r.PathValue("doctype"), Name: name, Modified: updated.Modified}
			if err := scope.Realtime.Publish(r.Context(), event); err != nil {
				log.Printf("publish realtime update: %v", err)
			}
		}
		publishListUpdate(r.Context(), scope, r.PathValue("doctype"), name, updated.Owner)
		writeResourceDocument(w, updated.Document)
	})
	return mux
}
