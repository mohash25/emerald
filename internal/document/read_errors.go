package document

import (
	"errors"
	"fmt"

	"emerald/internal/database/postgres"
	"emerald/internal/metadata"
)

var (
	// ErrNotFound identifies a document name absent from the requested site.
	ErrNotFound = errors.New("document not found")
	// ErrPermissionDenied identifies a read rejected by the permission engine.
	ErrPermissionDenied = errors.New("document read permission denied")
	// ErrSiteMismatch identifies a request routed to a different site.
	ErrSiteMismatch = errors.New("site does not match reader")
	// ErrInvalidRequest identifies a missing or invalid read argument.
	ErrInvalidRequest = errors.New("invalid document read request")
	// ErrInvalidMetadata identifies inconsistent or unsafe DocType metadata.
	ErrInvalidMetadata = metadata.ErrInvalidMetadata
	// ErrInvalidDocument identifies an invalid database row.
	ErrInvalidDocument = postgres.ErrInvalidRow
	// ErrReaderUnavailable identifies a reader missing its site, database or read policy.
	ErrReaderUnavailable = errors.New("document reader is not initialized")
	// ErrUnknownDocType identifies a DocType absent from the site's metadata.
	ErrUnknownDocType = metadata.ErrUnknownDocType
	// ErrUnsupportedDocType identifies a DocType outside the stored, named row contract.
	ErrUnsupportedDocType = errors.New("unsupported DocType")
)

// ReadError adds site, document, and failure context to a read error.
// The underlying cause remains available through Unwrap.
type ReadError struct {
	Site    string
	Doctype string
	Name    string
	Cause   error
}

// Error returns a contextual description of the failed document read.
func (err *ReadError) Error() string {
	if err == nil {
		return "<nil>"
	}
	return fmt.Sprintf("read %s %q on site %q: %v", err.Doctype, err.Name, err.Site, err.Cause)
}

// Unwrap returns the underlying cause for errors.Is and errors.As.
func (err *ReadError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Cause
}
