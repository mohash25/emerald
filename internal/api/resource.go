package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"emerald/internal/document"
	"emerald/internal/metadata"
	"emerald/internal/permission"
	"emerald/internal/realtime"
	"emerald/internal/schema"
)

var (
	// ErrUnknownSite reports a request outside the web layer's site routing.
	ErrUnknownSite = errors.New("unknown request site")
	// ErrUnauthenticated reports a request without an authenticated actor.
	ErrUnauthenticated = errors.New("request actor is unauthenticated")
	// ErrCSRFToken reports a cookie-authenticated write with an invalid CSRF token.
	ErrCSRFToken = errors.New("invalid CSRF token")
	// ErrSessionExpired identifies a stale browser session cookie.
	ErrSessionExpired = errors.New("browser session expired")
)

// DocumentRequest carries the trusted site, authenticated actor, and document operations
// selected by the web layer for this request.
type DocumentRequest struct {
	Site         string
	Actor        string
	Reader       *document.Reader
	ListPolicy   document.ListPolicy
	UpdatePolicy document.UpdatePolicy
	Realtime     *realtime.Bridge
	DeletePolicy document.DeletePolicy
	Creator      *document.Creator
	Forms        *metadata.FormReader
	Permissions  *permission.Engine
	DocTypes     *schema.DocTypeAuthor
}

// ResolveDocumentRequest selects the route's configured site and authenticates
// its actor. Its services must all belong to that site. Return ErrUnknownSite
// or ErrUnauthenticated before handing a rejected request to the handler.
type ResolveDocumentRequest func(*http.Request) (DocumentRequest, error)

// writeResourceDocument encodes a resource in the Frappe v1 data envelope before sending headers.
func writeResourceDocument(w http.ResponseWriter, doc document.Document) {
	// Encode before emitting headers so failures cannot leave partial data.
	body, err := json.Marshal(resourceResponse{Data: doc})
	if err != nil {
		writeResourceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, body)
}

type resourceResponse struct {
	Data document.Document `json:"data"`
}

type resourceError struct {
	Type string `json:"exc_type"`
}

type resourceMessage struct {
	Type    string `json:"exc_type"`
	Message string `json:"message"`
}

// writeResourceError maps internal failures to HTTP status and the public Frappe exception type.
func writeResourceError(w http.ResponseWriter, err error) {
	status, kind := http.StatusInternalServerError, "InternalServerError"
	switch {
	case errors.Is(err, ErrCSRFToken):
		status, kind = http.StatusBadRequest, "CSRFTokenError"
	case errors.Is(err, ErrSessionExpired):
		status, kind = http.StatusUnauthorized, "SessionExpired"
	case errors.Is(err, ErrUnauthenticated):
		status, kind = http.StatusUnauthorized, "AuthenticationError"
	case errors.Is(err, ErrUnknownSite),
		errors.Is(err, document.ErrNotFound), errors.Is(err, document.ErrUnknownDocType):
		status, kind = http.StatusNotFound, "DoesNotExistError"
	case errors.Is(err, document.ErrPermissionDenied), errors.Is(err, document.ErrWritePermissionDenied), errors.Is(err, document.ErrCreatePermissionDenied),
		errors.Is(err, metadata.ErrFormPermissionDenied), errors.Is(err, schema.ErrAuthoringDenied), errors.Is(err, permission.ErrDenied):
		status, kind = http.StatusForbidden, "PermissionError"
	case errors.Is(err, schema.ErrDocTypeExists), errors.Is(err, document.ErrDuplicateName):
		status, kind = http.StatusConflict, "DuplicateEntryError"
	case errors.Is(err, schema.ErrRepeatedField):
		status, kind = http.StatusExpectationFailed, "UniqueFieldnameError"
	case errors.Is(err, document.ErrStaleDocument):
		status, kind = http.StatusExpectationFailed, "TimestampMismatchError"
	case errors.Is(err, document.ErrMandatoryField):
		status, kind = http.StatusExpectationFailed, "MandatoryError"
	case errors.Is(err, document.ErrLinkedDocument):
		status, kind = http.StatusExpectationFailed, "LinkExistsError"
	case errors.Is(err, document.ErrInvalidLink):
		status, kind = http.StatusExpectationFailed, "LinkValidationError"
	case errors.Is(err, document.ErrValidation), errors.Is(err, document.ErrInvalidSelect), errors.Is(err, schema.ErrInvalidTableTarget), errors.Is(err, schema.ErrInvalidLinkTarget):
		status, kind = http.StatusExpectationFailed, "ValidationError"
	case errors.Is(err, document.ErrPasswordRequirements):
		status, kind = http.StatusExpectationFailed, "ValidationError"
	case errors.Is(err, document.ErrInvalidRequest), errors.Is(err, metadata.ErrInvalidFormRequest), errors.Is(err, schema.ErrInvalidDraft), errors.Is(err, permission.ErrInvalid):
		status, kind = http.StatusBadRequest, "ValidationError"
	case errors.Is(err, document.ErrUnsupportedDocType), errors.Is(err, errUnsupportedReadOption),
		errors.Is(err, metadata.ErrUnsupportedForm):
		status, kind = http.StatusNotImplemented, "NotImplementedError"
	}
	// Only the public exception type crosses the HTTP boundary.
	body, _ := json.Marshal(resourceError{Type: kind})
	if errors.Is(err, document.ErrPasswordRequirements) {
		body, _ = json.Marshal(resourceMessage{Type: kind, Message: "Password requirements not met"})
	}
	writeJSON(w, status, body)
}

// writeJSON sends an encoded response and disables caching for site API data.
func writeJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
