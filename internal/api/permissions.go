package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"emerald/internal/document"
	"emerald/internal/permission"
)

// PermissionsPath is the Desk administration endpoint for site role rules.
const PermissionsPath = "/api/method/emerald.desk.role_permissions"

// NewPermissionsHandler reads and changes role membership and DocType rules.
func NewPermissionsHandler(resolve ResolveDocumentRequest) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		engine := scope.Permissions
		if engine == nil {
			writeResourceError(w, document.ErrNotFound)
			return
		}
		if !engine.CanManage(scope.Site, scope.Actor) {
			writeResourceError(w, permission.ErrDenied)
			return
		}
		var result permission.Settings
		if r.Method == http.MethodGet {
			query := r.URL.Query()
			if len(query) == 0 {
				writeJSON(w, http.StatusOK, []byte(`{"message":true}`))
				return
			}
			level := 0
			if query.Has("permlevel") {
				level, err = strconv.Atoi(query.Get("permlevel"))
				if err != nil {
					writeResourceError(w, permission.ErrInvalid)
					return
				}
			}
			result, err = engine.Settings(r.Context(), scope.Site, scope.Actor, permission.Settings{
				User: query.Get("user"), Role: query.Get("role"), DocType: query.Get("doctype"), Level: level,
			})
		} else {
			var draft *permission.Settings
			var extra json.RawMessage
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&draft); err != nil || draft == nil || decoder.Decode(&extra) != io.EOF {
				writeResourceError(w, permission.ErrInvalid)
				return
			}
			result, err = engine.SaveSettings(r.Context(), scope.Site, scope.Actor, *draft)
		}
		if err != nil {
			writeResourceError(w, err)
			return
		}
		body, err := json.Marshal(struct {
			Message permission.Settings `json:"message"`
		}{Message: result})
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
}
