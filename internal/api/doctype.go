package api

import (
	"encoding/json"
	"io"
	"net/http"

	"emerald/internal/document"
	"emerald/internal/metadata"
	"emerald/internal/schema"
)

// DocTypeListPath serves the site-local Desk navigation.
const DocTypeListPath = "/api/method/emerald.desk.list_doctypes"

// ChildDocTypeListPath serves Table field options for the DocType editor.
const ChildDocTypeListPath = "/api/method/emerald.desk.list_child_doctypes"

// NewChildDocTypeListHandler lists available Table targets for authorized authors.
func NewChildDocTypeListHandler(resolve ResolveDocumentRequest) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if scope.DocTypes == nil {
			writeResourceError(w, document.ErrNotFound)
			return
		}
		names, err := scope.DocTypes.ListChildTypes(r.Context(), scope.Site, scope.Actor)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		body, err := json.Marshal(struct {
			Message []string `json:"message"`
		}{Message: names})
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
}

// NewDocTypeCreateHandler serves POST /api/resource/DocType for sites that
// enable interactive schema authoring.
func NewDocTypeCreateHandler(resolve ResolveDocumentRequest) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if scope.DocTypes == nil {
			writeResourceError(w, document.ErrNotFound)
			return
		}
		var draft *schema.DocTypeDraft
		var extra json.RawMessage
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&draft); err != nil || draft == nil || decoder.Decode(&extra) != io.EOF {
			writeResourceError(w, schema.ErrInvalidDraft)
			return
		}
		created, err := scope.DocTypes.Create(r.Context(), scope.Site, scope.Actor, *draft)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		body, err := json.Marshal(struct {
			Data schema.DocTypeDraft `json:"data"`
		}{Data: created})
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
}

// NewDocTypeListHandler exposes the forms permitted for the current actor.
func NewDocTypeListHandler(resolve ResolveDocumentRequest) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if scope.Forms == nil {
			writeResourceError(w, metadata.ErrUnknownDocType)
			return
		}
		names, err := scope.Forms.List(r.Context(), scope.Site, scope.Actor)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		body, err := json.Marshal(struct {
			Message []string `json:"message"`
		}{Message: names})
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
}
