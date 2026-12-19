package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"emerald/internal/document"
)

// NewResourceCreateHandler serves POST /api/resource/{doctype} for sites
// that supply a document creator.
func NewResourceCreateHandler(resolve ResolveDocumentRequest) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/resource/{doctype}", func(w http.ResponseWriter, r *http.Request) {
		if resolve == nil {
			writeResourceError(w, document.ErrReaderUnavailable)
			return
		}
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if strings.TrimSpace(scope.Actor) == "" || scope.Actor == "Guest" {
			writeResourceError(w, ErrUnauthenticated)
			return
		}
		if scope.Creator == nil {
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
		doctype := r.PathValue("doctype")
		doc, err := scope.Creator.Create(r.Context(), scope.Site, scope.Actor, doctype, input)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if name, ok := doc["name"].(string); ok {
			publishListUpdate(r.Context(), scope, doctype, name, scope.Actor)
		}
		writeResourceDocument(w, doc)
	})
	return mux
}
