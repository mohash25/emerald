package document

import (
	"context"
	"database/sql"
	"fmt"

	"emerald/internal/database/postgres"
	"emerald/internal/metadata"
)

// GetDocInTransaction loads a document for a trusted operation that already owns
// the site transaction. With forUpdate it locks the parent before reading.
func GetDocInTransaction(ctx context.Context, tx *sql.Tx, doctype, name string, forUpdate bool) (Document, error) {
	if forUpdate {
		_, doc, err := loadLockedRecord(ctx, tx, doctype, name, "")
		return doc, err
	}
	doc, _, _, err := loadNamedDocument(ctx, tx, doctype, name, "")
	return doc, err
}

// loadNamedDocument resolves stored metadata and hydrates the named record through the same transaction.
func loadNamedDocument(ctx context.Context, tx *sql.Tx, doctype, name, actor string) (Document, metadata.StoredDocType, map[string]metadata.StoredDocType, error) {
	meta, err := metadata.LoadDocType(ctx, tx, doctype)
	if err != nil {
		return nil, meta, nil, err
	}
	doc, children, err := loadFromDB(ctx, tx, meta, name, actor)
	return doc, meta, children, err
}

// loadFromDB follows the named-record path in Frappe's Document.load_from_db.
// The returned child metadata is reused during filtering so permissions use
// the same field definitions that guided loading.
func loadFromDB(ctx context.Context, tx *sql.Tx, meta metadata.StoredDocType, name, actor string) (Document, map[string]metadata.StoredDocType, error) {
	if meta.Virtual {
		return nil, nil, ErrUnsupportedDocType
	}
	if meta.Single {
		doc, err := loadSingle(ctx, tx, meta, false, actor, name)
		return doc, nil, err
	}
	docs, err := queryDocuments(ctx, tx, meta.Name, `SELECT * FROM `+meta.Table+` WHERE "name" = $1`, name)
	if err != nil {
		return nil, nil, err
	}
	if len(docs) == 0 {
		return nil, nil, ErrNotFound
	}
	if len(docs) != 1 {
		return nil, nil, fmt.Errorf("%w: duplicate name %q", ErrInvalidDocument, name)
	}

	doc := docs[0]
	children := make(map[string]metadata.StoredDocType)
	if meta.IsChild {
		return doc, children, nil
	}
	for _, field := range meta.Fields {
		if !field.IsTable() || field.Virtual {
			continue
		}
		// Multiple fields can point at the same child DocType. Reuse its
		// metadata while loading each field’s rows separately.
		child, ok := children[field.Options]
		if !ok {
			child, err = metadata.LoadDocType(ctx, tx, field.Options)
			if err != nil {
				return nil, nil, fmt.Errorf("resolve child table %q: %w", field.Name, err)
			}
			if !child.IsChild || child.Single {
				return nil, nil, fmt.Errorf("%w: %q is not a child table", ErrInvalidMetadata, field.Options)
			}
			children[field.Options] = child
		}
		if child.Virtual {
			continue
		}
		// Parent names can repeat across DocTypes and fields. All three keys
		// identify which rows belong to this child collection.
		query := `SELECT * FROM ` + child.Table +
			` WHERE "parent" = $1 AND "parenttype" = $2 AND "parentfield" = $3 ORDER BY "idx" ASC`
		rows, err := queryDocuments(ctx, tx, child.Name, query, doc["name"], meta.Name, field.Name)
		if err != nil {
			return nil, nil, fmt.Errorf("load child table %q: %w", field.Name, err)
		}
		doc[field.Name] = rows
	}
	return doc, children, nil
}

// queryDocuments adds Frappe document identity to rows decoded by PostgreSQL.
func queryDocuments(ctx context.Context, tx *sql.Tx, doctype, query string, args ...any) ([]Document, error) {
	rows, err := postgres.QueryRows(ctx, tx, doctype, query, args...)
	if err != nil {
		return nil, err
	}
	docs := make([]Document, 0, len(rows))
	for _, row := range rows {
		if name, ok := row["name"].(string); !ok || name == "" {
			return nil, fmt.Errorf("%w: %q row has no name", ErrInvalidDocument, doctype)
		}
		row["doctype"] = doctype
		docs = append(docs, Document(row))
	}
	return docs, nil
}
