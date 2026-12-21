package document

import (
	"context"
	"database/sql"
	"fmt"

	"emerald/internal/metadata"
)

// ReadPolicy evaluates record access and grants additional field permission
// levels. It receives the complete document and the operation's transaction.
// Policy queries must be read-only and leave the document intact.
type ReadPolicy func(ctx context.Context, tx *sql.Tx, site, actor string, doc Document) (ReadAccess, error)

// ReadAccess permits a record read when Allowed is true. Level zero is
// implicit. Additional field levels apply to the parent and its child rows.
type ReadAccess struct {
	Allowed    bool
	PermLevels []int
}

// applyReadPermissions checks the loaded record before building the
// client-visible document from its authorized field levels.
func (reader *Reader) applyReadPermissions(ctx context.Context, tx *sql.Tx, actor string, doc Document, meta metadata.StoredDocType, children map[string]metadata.StoredDocType) (Document, error) {
	// A child record inherits access through its parent. A direct client
	// read has no verified parent grant.
	if meta.IsChild {
		return nil, ErrPermissionDenied
	}
	access, err := reader.policy(ctx, tx, reader.site, actor, doc)
	if err != nil {
		return nil, fmt.Errorf("check record read permission: %w", err)
	}
	if !access.Allowed {
		return nil, ErrPermissionDenied
	}
	// A record grant, including a share, starts with level-zero fields.
	// The policy supplies any additional readable levels.
	levels := map[int]bool{0: true}
	for _, level := range access.PermLevels {
		levels[level] = true
	}
	return filterFields(doc, meta, children, levels), nil
}

// filterFields builds a client document from standard properties and fields
// authorized by the stored metadata. The complete document stays intact.
func filterFields(doc Document, meta metadata.StoredDocType, children map[string]metadata.StoredDocType, levels map[int]bool) Document {
	visible := make(Document)
	for _, name := range []string{"doctype", "name", "owner", "creation", "modified", "modified_by", "docstatus", "idx"} {
		if value := doc[name]; value != nil {
			visible[name] = value
		}
	}
	if meta.IsChild {
		for _, name := range []string{"parent", "parenttype", "parentfield"} {
			if value := doc[name]; value != nil {
				visible[name] = value
			}
		}
	}

	for _, field := range meta.Fields {
		// With no mask grant resolver, omit masked values at the boundary.
		if !levels[field.PermLevel] || field.Virtual || field.Masked {
			delete(visible, field.Name)
			continue
		}
		value := doc[field.Name]
		if field.IsTable() {
			rows, ok := value.([]Document)
			if !ok {
				continue
			}
			// Child fields inherit the parent’s permitted levels. The child
			// metadata supplies the required level for each of its fields.
			filtered := make([]Document, 0, len(rows))
			for _, row := range rows {
				filtered = append(filtered, filterFields(row, children[field.Options], nil, levels))
			}
			visible[field.Name] = filtered
		} else if value != nil {
			visible[field.Name] = value
		}
	}
	return visible
}
