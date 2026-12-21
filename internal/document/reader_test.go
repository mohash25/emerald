package document_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"emerald/internal/document"
)

// TestNewReaderRequiresSiteAndDatabase verifies that a reader needs a site binding and database.
func TestNewReaderRequiresSiteAndDatabase(t *testing.T) {
	for _, test := range []struct {
		name string
		site string
		db   *sql.DB
	}{
		{name: "empty site", db: &sql.DB{}},
		{name: "nil database", site: "reference-a.test"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := document.NewReader(test.site, test.db, fixturePolicy, nil)
			if !errors.Is(err, document.ErrReaderUnavailable) {
				t.Fatalf("want document.ErrReaderUnavailable, got %v", err)
			}
		})
	}
}

// TestReadRejectsInvalidContextBeforeDatabaseAccess checks request validation without opening a database transaction.
func TestReadRejectsInvalidContextBeforeDatabaseAccess(t *testing.T) {
	db := &sql.DB{}
	reader, err := document.NewReader("reference-a.test", db, fixturePolicy, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name    string
		actor   string
		docName string
		cause   error
	}{
		{name: "missing actor", actor: "", docName: "TODO-1", cause: document.ErrInvalidRequest},
		{name: "guest actor", actor: "Guest", docName: "TODO-1", cause: document.ErrInvalidRequest},
		{name: "missing name", actor: "reader@example.test", docName: " ", cause: document.ErrInvalidRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := reader.Read(context.Background(), test.actor, "Example", test.docName)
			if !errors.Is(err, test.cause) {
				t.Fatalf("want %v, got %v", test.cause, err)
			}
			var readError *document.ReadError
			if !errors.As(fmt.Errorf("load response: %w", err), &readError) {
				t.Fatalf("wrapped error %v lost ReadError", err)
			}
			if readError.Doctype != "Example" {
				t.Fatalf("Doctype = %q, want Example", readError.Doctype)
			}
		})
	}

	var nilContext context.Context
	_, err = reader.Read(nilContext, "reader@example.test", "Example", "TODO-1")
	if !errors.Is(err, document.ErrInvalidRequest) {
		t.Fatalf("nil context: want document.ErrInvalidRequest, got %v", err)
	}
}

// TestReadErrorPreservesDatabaseCause verifies error context and unwrapping.
func TestReadErrorPreservesDatabaseCause(t *testing.T) {
	databaseFailure := errors.New("database unavailable")
	err := &document.ReadError{
		Site:    "reference-a.test",
		Doctype: "Example",
		Name:    "TODO-1",
		Cause:   fmt.Errorf("query site database: %w", databaseFailure),
	}
	wrapped := fmt.Errorf("load ToDo response: %w", err)
	var readError *document.ReadError
	if !errors.As(wrapped, &readError) {
		t.Fatal("errors.As did not find ReadError through caller wrapping")
	}
	if !errors.Is(wrapped, databaseFailure) {
		t.Fatal("errors.Is did not find the database cause through caller wrapping")
	}
	if got := readError.Error(); got != `read Example "TODO-1" on site "reference-a.test": query site database: database unavailable` {
		t.Fatalf("unexpected contextual error: %s", got)
	}
}

// TestReaderRequiresReadPolicy verifies that client reads cannot be configured without a policy.
func TestReaderRequiresReadPolicy(t *testing.T) {
	if _, err := document.NewReader("reference-a.test", &sql.DB{}, nil, nil); !errors.Is(err, document.ErrReaderUnavailable) {
		t.Fatalf("want document.ErrReaderUnavailable, got %v", err)
	}
}
