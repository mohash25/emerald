package api

import (
	"encoding/json"
	"io"
	"net/http"

	"emerald/internal/document"
	"emerald/internal/permission"
)

// UserPermissionsPath is the Desk endpoint for administering linked-record rules.
const UserPermissionsPath = "/api/method/emerald.desk.user_permissions"

// NewUserPermissionsHandler lists, adds and removes the addressed user's rules.
func NewUserPermissionsHandler(resolve ResolveDocumentRequest) http.Handler {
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
		user := r.URL.Query().Get("user")
		if r.Method == http.MethodPut {
			var draft *struct {
				permission.UserPermission
				Allowed *bool `json:"allowed"`
			}
			var extra json.RawMessage
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&draft); err != nil || draft == nil || draft.Allowed == nil || decoder.Decode(&extra) != io.EOF {
				writeResourceError(w, permission.ErrInvalid)
				return
			}
			user = draft.User
			if err := engine.SetUserPermission(r.Context(), scope.Site, scope.Actor, draft.UserPermission, *draft.Allowed); err != nil {
				writeResourceError(w, err)
				return
			}
		}
		rules, err := engine.UserPermissions(r.Context(), scope.Site, scope.Actor, user)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		body, err := json.Marshal(struct {
			Message []permission.UserPermission `json:"message"`
		}{Message: rules})
		if err != nil {
			writeResourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
}
