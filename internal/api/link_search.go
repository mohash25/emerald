package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"emerald/internal/document"
)

// LinkSearchPath is the form method for permission-filtered Link suggestions.
const LinkSearchPath = "/api/method/frappe.desk.search.search_link"

// NewLinkSearchHandler reads one page of Link suggestions for the active site.
func NewLinkSearchHandler(resolve ResolveDocumentRequest) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		query := r.URL.Query()
		limit, start := 10, 0
		if query.Has("page_length") {
			limit, err = strconv.Atoi(query.Get("page_length"))
			if err != nil {
				writeResourceError(w, document.ErrInvalidRequest)
				return
			}
		}
		if query.Has("start") {
			start, err = strconv.Atoi(query.Get("start"))
			if err != nil {
				writeResourceError(w, document.ErrInvalidRequest)
				return
			}
		}
		matches, err := scope.Reader.SearchLinks(r.Context(), scope.Site, scope.Actor,
			query.Get("reference_doctype"), query.Get("link_fieldname"), query.Get("doctype"),
			query.Get("txt"), limit, start, scope.ListPolicy)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		body, err := json.Marshal(struct {
			Message []document.LinkMatch `json:"message"`
		}{Message: matches})
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
}
