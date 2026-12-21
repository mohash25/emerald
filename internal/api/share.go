package api

import (
	"encoding/json"
	"io"
	"math"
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

// NewShareHandler serves the single-user subset of Frappe sharing.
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
			doctype, name := query.Get("doctype"), query.Get("name")
			shares, err := engine.SharedUsers(r.Context(), scope.Actor, doctype, name)
			writeMethodResponse(w, struct {
				Message []map[string]any `json:"message"`
			}{shares}, err)
			return
		}
		draft, err := decodeShare(w, r)
		if err != nil {
			writeResourceError(w, err)
			return
		}
		add := r.URL.Path == ShareAddPath
		if draft.Write < 0 || draft.Write > 1 || draft.Share != 0 || draft.Submit != 0 || draft.Everyone != 0 || draft.Notify != 0 ||
			(!add && ((draft.Permission != "read" && draft.Permission != "write") || (draft.Value != 0 && draft.Value != 1))) {
			writeResourceError(w, document.ErrUnsupportedDocType)
			return
		}
		if (add || draft.Value == 1) && draft.User == "" {
			draft.User = scope.Actor
		}
		var share *permission.DocShare
		if add {
			share, err = engine.AddShare(r.Context(), scope.Actor, draft.Doctype, draft.Name, draft.User, draft.Write == 1)
		} else {
			share, err = engine.SetSharePermission(r.Context(), scope.Actor, draft.Doctype, draft.Name, draft.User, draft.Permission, draft.Value == 1)
		}
		writeMethodResponse(w, struct {
			Message *permission.DocShare `json:"message,omitempty"`
		}{share}, err)
	})
}

type shareDraft struct {
	Doctype    string    `json:"doctype"`
	Name       string    `json:"name"`
	User       string    `json:"user"`
	Permission string    `json:"permission_to"`
	Value      shareFlag `json:"value"`
	Read       shareFlag `json:"read"`
	Write      shareFlag `json:"write"`
	Share      shareFlag `json:"share"`
	Submit     shareFlag `json:"submit"`
	Everyone   shareFlag `json:"everyone"`
	Notify     shareFlag `json:"notify"`
}

// Frappe accepts boolean, numeric, and string flags on the share methods.
type shareFlag int

func (flag *shareFlag) UnmarshalJSON(raw []byte) error {
	value := string(raw)
	if len(raw) > 0 && raw[0] == '"' {
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
	}
	*flag = parseShareFlag(value)
	return nil
}

func parseShareFlag(value string) shareFlag {
	switch strings.TrimSpace(value) {
	case "true":
		return 1
	case "false":
		return 0
	default:
		number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number > math.MaxInt32 || number < math.MinInt32 {
			return 0
		}
		return shareFlag(number)
	}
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
	for name, field := range map[string]*shareFlag{
		"value": &draft.Value, "read": &draft.Read, "write": &draft.Write, "share": &draft.Share,
		"submit": &draft.Submit, "everyone": &draft.Everyone, "notify": &draft.Notify,
	} {
		if r.PostForm.Has(name) {
			*field = parseShareFlag(r.PostForm.Get(name))
		}
	}
	return &draft, nil
}

func writeMethodResponse(w http.ResponseWriter, value any, err error) {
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
