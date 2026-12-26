package document

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Controller owns DocType-specific naming and lifecycle rules for a regular save.
type Controller interface {
	DocType() string
	PrepareSave(context.Context, *sql.Tx, Document, []int, map[string]json.RawMessage) (SaveHooks, error)
}

// SaveHooks carries the controller's naming decision and transaction boundaries.
type SaveHooks struct {
	Name        string
	AfterSave   func(Document) error
	AfterCommit func()
}

// prepareSave runs the registered controller after the operation's permission check.
func (reader *Reader) prepareSave(ctx context.Context, tx *sql.Tx, doctype string, current Document, levels []int, input map[string]json.RawMessage) (SaveHooks, error) {
	if controller := reader.controllers[doctype]; controller != nil {
		return controller.PrepareSave(ctx, tx, current, levels, input)
	}
	return SaveHooks{}, nil
}
