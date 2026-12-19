package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"emerald/internal/document"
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
		doc, err := scope.Reader.Update(r.Context(), scope.Site, scope.Actor, r.PathValue("doctype"), name, scope.UpdatePolicy, input)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeResourceDocument(w, doc)
	})
	return mux
}
