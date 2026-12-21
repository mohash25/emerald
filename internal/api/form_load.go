package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"emerald/internal/document"
	"emerald/internal/metadata"
	"emerald/internal/permission"
)

// FormMetadataPath is the v1 Desk method used by frappe.model.with_doctype.
const FormMetadataPath = "/api/method/frappe.desk.form.load.getdoctype"

// NewFormMetadataHandler serves the regular DocType metadata bundle used
// by the pinned Desk client.
func NewFormMetadataHandler(resolve ResolveDocumentRequest) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if resolve == nil {
			writeResourceError(w, document.ErrReaderUnavailable)
			return
		}
		scope, err := resolve(r)
		if errors.Is(err, ErrUnauthenticated) {
			err = metadata.ErrFormPermissionDenied
		}
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if scope.Forms == nil {
			writeResourceError(w, metadata.ErrUnknownDocType)
			return
		}

		forms, err := scope.Forms.ReadBundle(r.Context(), scope.Actor, r.URL.Query().Get("doctype"))
		if err != nil {
			writeResourceError(w, err)
			return
		}
		body, err := json.Marshal(struct {
			Docs         []metadata.FormDocType `json:"docs"`
			UserSettings string                 `json:"user_settings"`
		}{Docs: forms, UserSettings: "{}"})
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
}

// FormDocInfoPath is the Desk form endpoint for document-specific information.
const FormDocInfoPath = "/api/method/frappe.desk.form.load.get_docinfo"

// NewFormDocInfoHandler exposes the form information used by Desk sharing.
func NewFormDocInfoHandler(resolve ResolveDocumentRequest) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if scope.Permissions == nil {
			writeResourceError(w, document.ErrNotFound)
			return
		}
		query := r.URL.Query()
		info, err := scope.Permissions.ShareInfo(r.Context(), scope.Actor, query.Get("doctype"), query.Get("name"))
		writeMethodResponse(w, struct {
			DocInfo permission.DocumentShareInfo `json:"docinfo"`
		}{info}, err)
	})
}
