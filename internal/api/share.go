package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"emerald/internal/document"
	"emerald/internal/permission"
)

const (
	// ShareAddPath is the public Frappe method for creating a share.
	ShareAddPath = "/api/method/frappe.share.add"
	// ShareSetPermissionPath changes an existing share's permission.
	ShareSetPermissionPath = "/api/method/frappe.share.set_permission"
	// ShareUsersPath lists the users with access through a share.
	ShareUsersPath = "/api/method/frappe.share.get_users"
)

// NewShareHandler serves the read-only, single-user subset of Frappe sharing.
func NewShareHandler(resolve ResolveDocumentRequest) http.Handler {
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
		if r.Method == http.MethodGet {
			query := r.URL.Query()
			shares, manage, err := engine.Shares(r.Context(), scope.Site, scope.Actor, query.Get("doctype"), query.Get("name"))
			writeShareResponse(w, struct {
				Message  []permission.DocShare `json:"message"`
				CanShare bool                  `json:"emerald_can_share"`
			}{shares, manage}, err)
			return
		}
		draft, err := decodeShare(w, r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		if draft.Write != 0 || draft.Share != 0 || draft.Submit != 0 || draft.Everyone != 0 || draft.Notify != 0 ||
			(r.URL.Path == ShareSetPermissionPath && (draft.Permission != "read" || (draft.Value != 0 && draft.Value != 1))) {
			writeResourceError(w, document.ErrUnsupportedDocType)
			return
		}
		allowed := r.URL.Path == ShareAddPath || draft.Value == 1
		if allowed && draft.User == "" {
			draft.User = scope.Actor
		}
		share, err := engine.SetReadShare(r.Context(), scope.Site, scope.Actor, draft.Doctype, draft.Name, draft.User, allowed)
		writeShareResponse(w, struct {
			Message *permission.DocShare `json:"message"`
		}{share}, err)
	})
}

type shareDraft struct {
	Doctype    string `json:"doctype"`
	Name       string `json:"name"`
	User       string `json:"user"`
	Permission string `json:"permission_to"`
	Value      int    `json:"value"`
	Read       int    `json:"read"`
	Write      int    `json:"write"`
	Share      int    `json:"share"`
	Submit     int    `json:"submit"`
	Everyone   int    `json:"everyone"`
	Notify     int    `json:"notify"`
}

func decodeShare(w http.ResponseWriter, r *http.Request) (*shareDraft, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	contentType, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	if contentType == "application/json" {
		draft := &shareDraft{Value: 1}
		var extra json.RawMessage
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&draft); err != nil || draft == nil || decoder.Decode(&extra) != io.EOF {
			return nil, permission.ErrInvalid
		}
		return draft, nil
	}
	if err := r.ParseForm(); err != nil {
		return nil, permission.ErrInvalid
	}
	draft := shareDraft{
		Doctype: r.PostForm.Get("doctype"), Name: r.PostForm.Get("name"), User: r.PostForm.Get("user"),
		Permission: r.PostForm.Get("permission_to"), Value: 1,
	}
	for name, field := range map[string]*int{
		"value": &draft.Value, "read": &draft.Read, "write": &draft.Write, "share": &draft.Share,
		"submit": &draft.Submit, "everyone": &draft.Everyone, "notify": &draft.Notify,
	} {
		if r.PostForm.Has(name) {
			value, err := strconv.Atoi(r.PostForm.Get(name))
			if err != nil {
				return nil, permission.ErrInvalid
			}
			*field = value
		}
	}
	return &draft, nil
}

func writeShareResponse(w http.ResponseWriter, value any, err error) {
	if err != nil {
		writeResourceError(w, err)
		return
	}
	body, err := json.Marshal(value)
	if err != nil {
		writeResourceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, body)
}
