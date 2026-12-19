package api

import (
	"net/http"
	"strings"

	"emerald/internal/document"
)

// NewResourceDeleteHandler serves DELETE /api/resource/{doctype}/{name}.
func NewResourceDeleteHandler(resolve ResolveDocumentRequest) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /api/resource/{doctype}/{name...}", func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		name := strings.TrimSuffix(r.PathValue("name"), "/")
		if scope.DeletePolicy == nil || name == "" {
			writeResourceError(w, document.ErrNotFound)
			return
		}
		doctype := r.PathValue("doctype")
		owner, err := scope.Reader.Delete(r.Context(), scope.Site, scope.Actor, doctype, name, scope.DeletePolicy)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		publishListUpdate(r.Context(), scope, doctype, name, owner)
		writeJSON(w, http.StatusAccepted, []byte(`{"data":"ok"}`))
	})
	return mux
}
