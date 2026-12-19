package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"emerald/internal/document"
)

// NewResourceListHandler serves a page of regular DocType records.
func NewResourceListHandler(resolve ResolveDocumentRequest) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/resource/{doctype}", func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if scope.ListPolicy == nil {
			writeResourceError(w, document.ErrNotFound)
			return
		}
		query := r.URL.Query()
		options := document.ListOptions{Limit: 20}
		for key, values := range query {
			value := values[0]
			switch key {
			case "fields":
				err = json.Unmarshal([]byte(value), &options.Fields)
			case "order_by":
				options.Order = strings.ToLower(strings.Join(strings.Fields(value), " "))
			case "limit_start":
				options.Start, err = strconv.Atoi(value)
			case "limit_page_length":
				options.Limit, err = strconv.Atoi(value)
			case "limit":
				// The alias is resolved below, independently of iteration order.
			default:
				writeResourceError(w, errUnsupportedReadOption)
				return
			}
			if err != nil {
				writeResourceError(w, document.ErrInvalidRequest)
				return
			}
		}
		if query.Has("limit") && !query.Has("limit_page_length") {
			options.Limit, err = strconv.Atoi(query.Get("limit"))
			if err != nil {
				writeResourceError(w, document.ErrInvalidRequest)
				return
			}
		}
		rows, err := scope.Reader.List(r.Context(), scope.Site, scope.Actor, r.PathValue("doctype"), scope.ListPolicy, options)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		body, err := json.Marshal(struct {
			Data []document.Document `json:"data"`
		}{Data: rows})
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
	return mux
}
