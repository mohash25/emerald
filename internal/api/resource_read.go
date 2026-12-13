package api

import (
	"errors"
	"net/http"
	"strings"

	"emerald/internal/document"
)

var errUnsupportedReadOption = errors.New("unsupported resource read option")

// NewResourceReadHandler serves GET /api/resource/{doctype}/{name}.
// It accepts Frappe's optional trailing slash and slash-containing names.
func NewResourceReadHandler(resolve ResolveDocumentRequest) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/resource/{doctype}/{name...}", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSuffix(r.PathValue("name"), "/")
		if name == "" {
			writeResourceError(w, document.ErrNotFound)
			return
		}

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
		// Method dispatch and expanded links are separate Frappe operations.
		// Reject those requests before invoking the named document reader.
		query := r.URL.Query()
		expandLinks := strings.ToLower(query.Get("expand_links"))
		if query.Has("run_method") || (expandLinks != "" && expandLinks != "0" && expandLinks != "false") {
			writeResourceError(w, errUnsupportedReadOption)
			return
		}
		doc, err := scope.Reader.Read(r.Context(), scope.Site, scope.Actor, r.PathValue("doctype"), name)
		if err != nil {
			writeResourceError(w, err)
			return
		}

		writeResourceDocument(w, doc)
	})
	return mux
}
