package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"emerald/internal/document"
)

var (
	// ErrUnknownSite reports a request outside the web layer's site routing.
	ErrUnknownSite = errors.New("unknown request site")
	// ErrUnauthenticated reports a request without an authenticated actor.
	ErrUnauthenticated = errors.New("request actor is unauthenticated")

	errUnsupportedReadOption = errors.New("unsupported resource read option")
)

// DocumentRequest carries the trusted site, authenticated actor, and reader
// selected by the web layer for this request.
type DocumentRequest struct {
	Site   string
	Actor  string
	Reader *document.Reader
}

// ResolveDocumentRequest resolves the route's site and authenticates its actor.
// Callers can return ErrUnknownSite or ErrUnauthenticated for rejected requests.
type ResolveDocumentRequest func(*http.Request) (DocumentRequest, error)

// NewResourceReadHandler serves GET /api/resource/{doctype}/{name}.
// It accepts Frappe's optional trailing slash and slash-containing names.
func NewResourceReadHandler(resolve ResolveDocumentRequest) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/resource/{doctype}/{name...}", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSuffix(r.PathValue("name"), "/")
		if name == "" {
			writeReadError(w, document.ErrNotFound)
			return
		}

		if resolve == nil {
			writeReadError(w, document.ErrReaderUnavailable)
			return
		}
		scope, err := resolve(r)
		if err != nil {
			writeReadError(w, err)
			return
		}
		if strings.TrimSpace(scope.Actor) == "" || scope.Actor == "Guest" {
			writeReadError(w, ErrUnauthenticated)
			return
		}
		// Method dispatch and expanded links are separate Frappe operations.
		// Reject those requests before invoking the named document reader.
		query := r.URL.Query()
		expandLinks := strings.ToLower(query.Get("expand_links"))
		if query.Has("run_method") || (expandLinks != "" && expandLinks != "0" && expandLinks != "false") {
			writeReadError(w, errUnsupportedReadOption)
			return
		}
		doc, err := scope.Reader.Read(r.Context(), scope.Site, scope.Actor, r.PathValue("doctype"), name)
		if err != nil {
			writeReadError(w, err)
			return
		}

		// Encode before writing headers so an encoding failure cannot leave a
		// partial success response containing document data.
		body, err := json.Marshal(resourceReadResponse{Data: doc})
		if err != nil {
			writeReadError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	})
	return mux
}

type resourceReadResponse struct {
	Data document.Document `json:"data"`
}

type resourceReadError struct {
	Type string `json:"exc_type"`
}

func writeReadError(w http.ResponseWriter, err error) {
	status, kind := http.StatusInternalServerError, "InternalServerError"
	switch {
	case errors.Is(err, ErrUnauthenticated):
		status, kind = http.StatusUnauthorized, "AuthenticationError"
	case errors.Is(err, ErrUnknownSite), errors.Is(err, document.ErrSiteMismatch),
		errors.Is(err, document.ErrNotFound), errors.Is(err, document.ErrUnknownDocType):
		status, kind = http.StatusNotFound, "DoesNotExistError"
	case errors.Is(err, document.ErrPermissionDenied):
		status, kind = http.StatusForbidden, "PermissionError"
	case errors.Is(err, document.ErrInvalidRequest):
		status, kind = http.StatusBadRequest, "ValidationError"
	case errors.Is(err, document.ErrUnsupportedDocType), errors.Is(err, errUnsupportedReadOption):
		status, kind = http.StatusNotImplemented, "NotImplementedError"
	}
	// Only the public exception type crosses the HTTP boundary.
	body, _ := json.Marshal(resourceReadError{Type: kind})
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
