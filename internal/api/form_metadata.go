package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"emerald/internal/document"
	"emerald/internal/metadata"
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

		// Desk supplies with_parent=1 even for regular DocTypes. These have
		// no parent bundle. Child DocTypes are outside this metadata slice.
		form, err := scope.Forms.Read(r.Context(), scope.Site, scope.Actor, r.URL.Query().Get("doctype"))
		if err != nil {
			writeResourceError(w, err)
			return
		}
		body, err := json.Marshal(struct {
			Docs         []metadata.FormDocType `json:"docs"`
			UserSettings string                 `json:"user_settings"`
		}{Docs: []metadata.FormDocType{form}, UserSettings: "{}"})
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
}
