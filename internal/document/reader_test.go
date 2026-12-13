package document_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"emerald/internal/document"
)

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
			_, err := document.NewReader(test.site, test.db, fixturePolicy)
			if !errors.Is(err, document.ErrReaderUnavailable) {
				t.Fatalf("want document.ErrReaderUnavailable, got %v", err)
			}
		})
	}
}

func TestReadRejectsInvalidContextBeforeDatabaseAccess(t *testing.T) {
	db := &sql.DB{}
	reader, err := document.NewReader("reference-a.test", db, fixturePolicy)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name    string
		site    string
		actor   string
		docName string
		cause   error
	}{
		{name: "site mismatch", site: "reference-b.test", actor: "reader@example.test", docName: "TODO-1", cause: document.ErrSiteMismatch},
		{name: "missing site", site: "", actor: "reader@example.test", docName: "TODO-1", cause: document.ErrInvalidRequest},
		{name: "missing actor", site: "reference-a.test", actor: "", docName: "TODO-1", cause: document.ErrInvalidRequest},
		{name: "guest actor", site: "reference-a.test", actor: "Guest", docName: "TODO-1", cause: document.ErrInvalidRequest},
		{name: "missing name", site: "reference-a.test", actor: "reader@example.test", docName: " ", cause: document.ErrInvalidRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := reader.Read(context.Background(), test.site, test.actor, "Example", test.docName)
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
	_, err = reader.Read(nilContext, "reference-a.test", "reader@example.test", "Example", "TODO-1")
	if !errors.Is(err, document.ErrInvalidRequest) {
		t.Fatalf("nil context: want document.ErrInvalidRequest, got %v", err)
	}
}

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

func TestReaderRequiresReadPolicy(t *testing.T) {
	if _, err := document.NewReader("reference-a.test", &sql.DB{}, nil); !errors.Is(err, document.ErrReaderUnavailable) {
		t.Fatalf("want document.ErrReaderUnavailable, got %v", err)
	}
}
