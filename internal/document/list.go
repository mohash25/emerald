package document

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"emerald/internal/database/postgres"
	"emerald/internal/metadata"
)

// ListAccess is the policy decision for a DocType query.
type ListAccess struct {
	// Allowed permits querying the DocType.
	Allowed bool

	// OwnerOnly restricts the query to the actor's records before pagination.
	OwnerOnly bool

	// PermLevels adds readable field levels to the default level 0.
	PermLevels []int

	// SelectFields restricts custom fields when the actor has Select alone.
	// A nil slice leaves the normal field permission checks in effect.
	SelectFields []string

	// Restrictions narrows the records the actor can query.
	Restrictions RecordRestrictions

	// SharedNames adds named read shares to the regular query scope.
	SharedNames   []string
	SharedOnly    bool
	ExcludedNames []string
}

// ListPolicy evaluates query access independently of named-record reads.
type ListPolicy func(ctx context.Context, tx *sql.Tx, site, actor, doctype string) (ListAccess, error)

// ListOptions describes a page of stored scalar fields.
type ListOptions struct {
	Fields []string
	Order  string
	Start  int
	Limit  int
}

// List returns the requested page from the site's regular DocType table.
func (reader *Reader) List(ctx context.Context, actor, doctype string, policy ListPolicy, options ListOptions) ([]Document, error) {
	if reader == nil || policy == nil {
		return nil, ErrReaderUnavailable
	}
	if ctx == nil || strings.TrimSpace(actor) == "" || actor == "Guest" || options.Start < 0 || options.Limit <= 0 || options.Limit > 100 {
		return nil, ErrInvalidRequest
	}
	tx, err := reader.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	meta, access, err := resolveListAccess(ctx, tx, reader.site, actor, doctype, policy)
	if err != nil {
		return nil, err
	}
	columns, err := listColumns(meta, access, options.Fields)
	if err != nil {
		return nil, err
	}
	order, err := listOrder(meta, access, options.Order)
	if err != nil {
		return nil, err
	}
	result, err := queryListPage(ctx, tx, meta, columns, order, actor, access, options)
	if err != nil {
		return nil, err
	}
	return result, tx.Commit()
}

// CheckListAccess authorizes a list subscription using the same policy as List.
func (reader *Reader) CheckListAccess(ctx context.Context, actor, doctype string, policy ListPolicy) (ListAccess, error) {
	if reader == nil || policy == nil {
		return ListAccess{}, ErrPermissionDenied
	}
	if ctx == nil || strings.TrimSpace(actor) == "" || actor == "Guest" || strings.TrimSpace(doctype) == "" {
		return ListAccess{}, ErrInvalidRequest
	}
	tx, err := reader.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return ListAccess{}, err
	}
	defer tx.Rollback()
	_, access, err := resolveListAccess(ctx, tx, reader.site, actor, doctype, policy)
	if err != nil {
		return ListAccess{}, err
	}
	return access, tx.Commit()
}

// resolveListAccess loads a queryable DocType and checks the actor's list or Link policy in the same transaction.
func resolveListAccess(ctx context.Context, tx *sql.Tx, site, actor, doctype string, policy ListPolicy) (metadata.StoredDocType, ListAccess, error) {
	meta, err := metadata.LoadDocType(ctx, tx, doctype)
	if errors.Is(err, metadata.ErrUnknownDocType) {
		return metadata.StoredDocType{}, ListAccess{}, ErrNotFound
	}
	if err != nil {
		return metadata.StoredDocType{}, ListAccess{}, err
	}
	if meta.Virtual || meta.Single || meta.IsChild {
		return metadata.StoredDocType{}, ListAccess{}, ErrUnsupportedDocType
	}
	access, err := policy(ctx, tx, site, actor, doctype)
	if err != nil {
		return metadata.StoredDocType{}, ListAccess{}, err
	}
	if !access.Allowed {
		return metadata.StoredDocType{}, ListAccess{}, ErrPermissionDenied
	}
	return meta, access, nil
}

// listOrder checks sort directions and field visibility, then adds a stable tie-breaker.
func listOrder(meta metadata.StoredDocType, access ListAccess, requested string) (string, error) {
	const defaultOrder = `"creation" DESC, "name" ASC`
	if strings.TrimSpace(requested) == "" {
		return defaultOrder, nil
	}
	var order []string
	var orderedByName bool
	for _, term := range strings.Split(requested, ",") {
		parts := strings.Fields(term)
		if len(parts) == 0 || len(parts) > 2 {
			return "", ErrInvalidRequest
		}
		field := parts[0]
		direction := "ASC"
		if len(parts) == 2 {
			direction = strings.ToUpper(parts[1])
			if direction != "ASC" && direction != "DESC" {
				return "", ErrInvalidRequest
			}
		}
		columns, err := listColumns(meta, access, []string{field})
		if err != nil {
			return "", err
		}
		// Ordering can reveal protected values even when the projection omits them.
		if len(columns) != 0 {
			order = append(order, columns[0]+" "+direction)
			orderedByName = orderedByName || field == "name"
		}
	}
	if len(order) == 0 {
		return defaultOrder, nil
	}
	if !orderedByName {
		order = append(order, `"name" ASC`)
	}
	return strings.Join(order, ", "), nil
}

// queryListPage applies permitted row predicates before fetching the requested offset and limit.
func queryListPage(ctx context.Context, tx *sql.Tx, meta metadata.StoredDocType, columns []string, order, actor string, access ListAccess, options ListOptions) ([]Document, error) {
	if len(columns) == 0 {
		return []Document{}, nil
	}

	// The projection, table and order come from metadata and the order allowlist.
	query := "SELECT " + strings.Join(columns, ", ") + " FROM " + meta.Table
	args := []any{options.Limit, options.Start}
	conditions, args, err := access.appendPredicates(args, actor)
	if err != nil {
		return nil, err
	}
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY " + order + " LIMIT $1 OFFSET $2"

	rows, err := postgres.QueryRows(ctx, tx, meta.Name, query, args...)
	if err != nil {
		return nil, err
	}
	result := make([]Document, 0, len(rows))
	for _, row := range rows {
		result = append(result, Document(row))
	}
	return result, nil
}

// listColumns quotes requested stored fields and omits fields the actor cannot read.
func listColumns(meta metadata.StoredDocType, access ListAccess, fields []string) ([]string, error) {
	levels := map[int]bool{0: true}
	for _, level := range access.PermLevels {
		levels[level] = true
	}
	allowed := map[string]bool{"name": true, "owner": true, "creation": true, "modified": true, "modified_by": true, "docstatus": true, "idx": true}
	for _, field := range meta.Fields {
		if !field.IsTable() && !field.IsLayout() {
			allowed[field.Name] = levels[field.PermLevel] && !field.Virtual && !field.Masked && field.Type != "Password" &&
				(access.SelectFields == nil || slices.Contains(access.SelectFields, field.Name))
		}
	}
	if len(fields) == 0 {
		fields = []string{"name"}
	}
	var columns []string
	for _, name := range fields {
		include, known := allowed[name]
		if !known {
			return nil, ErrInvalidRequest
		}
		if include {
			column, err := postgres.QuoteIdentifier(name)
			if err != nil {
				return nil, err
			}
			columns = append(columns, column)
		}
	}
	return columns, nil
}
