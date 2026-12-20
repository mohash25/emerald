package document

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"emerald/internal/metadata"
)

// ErrInvalidLink means a nonempty Link value has no target on the current site.
var ErrInvalidLink = errors.New("linked document does not exist")

// validateLinks checks the effective parent and child values in the write transaction.
// As in Frappe, existence validation and permission-filtered lookup are separate.
func validateLinks(ctx context.Context, tx *sql.Tx, meta metadata.StoredDocType, doc Document, children map[string]metadata.StoredDocType) error {
	for _, field := range meta.Fields {
		if field.IsTable() && !field.Virtual {
			child := children[field.Options]
			rows, _ := doc[field.Name].([]Document)
			for i, row := range rows {
				if err := validateLinks(ctx, tx, child, row, nil); err != nil {
					return fmt.Errorf("table %q row %d: %w", field.Name, i+1, err)
				}
			}
			continue
		}
		if field.Type != "Link" || field.Virtual || doc[field.Name] == nil || doc[field.Name] == "" {
			continue
		}
		name, ok := doc[field.Name].(string)
		if !ok {
			return ErrInvalidDocument
		}
		target, err := metadata.LoadDocType(ctx, tx, field.Options)
		if err != nil {
			return err
		}
		if target.IsChild || target.Single || target.Virtual {
			return ErrUnsupportedDocType
		}
		var exists bool
		query := `SELECT EXISTS (SELECT 1 FROM ` + target.Table + ` WHERE "name" = $1)`
		if err := tx.QueryRowContext(ctx, query, name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("%w: %q", ErrInvalidLink, field.Name)
		}
	}
	return nil
}

// LinkMatch is the suggestion shape used by Frappe's search_link method.
type LinkMatch struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// SearchLinks returns a bounded page for a Link on a parent or child DocType.
func (reader *Reader) SearchLinks(ctx context.Context, site, actor, source, field, target, text string, limit, start int, policy ListPolicy) ([]LinkMatch, error) {
	if reader == nil || policy == nil {
		return nil, ErrPermissionDenied
	}
	if site != reader.site {
		return nil, ErrSiteMismatch
	}
	if strings.TrimSpace(actor) == "" || actor == "Guest" || source == "" || field == "" || target == "" ||
		len(text) > 560 || strings.ContainsRune(text, 0) || limit < 1 || limit > 20 || start < 0 {
		return nil, ErrInvalidRequest
	}
	tx, err := reader.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	sourceMeta, err := metadata.LoadDocType(ctx, tx, source)
	if err != nil {
		return nil, err
	}
	var allowedField bool
	for _, candidate := range sourceMeta.Fields {
		if candidate.Name == field && candidate.Type == "Link" && candidate.Options == target &&
			!candidate.Virtual && !candidate.Masked && !sourceMeta.Single && !sourceMeta.Virtual {
			allowedField = true
			break
		}
	}
	if !allowedField {
		return nil, ErrInvalidRequest
	}
	meta, access, err := resolveListAccess(ctx, tx, site, actor, target, policy)
	if err != nil {
		return nil, err
	}
	title, showTitle, err := metadata.LoadLinkTitle(ctx, tx, target)
	if err != nil {
		return nil, err
	}
	titleColumn := `''`
	for _, candidate := range meta.Fields {
		if candidate.Name == title && (candidate.Type == "Data" || candidate.Type == "Link" || candidate.Type == "Select" ||
			candidate.Type == "Text" || candidate.Type == "Small Text" || candidate.Type == "Long Text") {
			columns, err := listColumns(meta, access, []string{title})
			if err != nil {
				return nil, err
			}
			if len(columns) > 0 {
				titleColumn = "COALESCE(" + columns[0] + ", '')"
			}
			break
		}
	}

	text = strings.TrimSpace(text)
	// Escape LIKE metacharacters so the typed text remains a literal substring.
	pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(text) + "%"
	query := `SELECT "name", ` + titleColumn + ` FROM ` + meta.Table +

		" WHERE "
	conditions := []string{`("name" ILIKE $1 ESCAPE '!' OR ` + titleColumn + ` ILIKE $1 ESCAPE '!')`}
	args := []any{pattern, text, limit, start}
	if access.OwnerOnly {
		conditions = append(conditions, `"owner" = $5`)
		args = append(args, actor)
	}
	for _, candidate := range meta.Fields {
		if candidate.Type != "Check" || candidate.Virtual {
			continue
		}
		switch candidate.Name {
		case "enabled":
			conditions = append(conditions, `"enabled" = 1`)
		case "disabled":
			conditions = append(conditions, `COALESCE("disabled", 0) <> 1`)
		}
	}
	conditions, args, err = access.Restrictions.appendPredicates(conditions, args)
	if err != nil {
		return nil, err
	}
	query += strings.Join(conditions, " AND ")
	query += ` ORDER BY starts_with(lower("name"), lower($2)) DESC, "name" ASC LIMIT $3 OFFSET $4`
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := []LinkMatch{}
	for rows.Next() {
		var value, title string
		if err := rows.Scan(&value, &title); err != nil {
			return nil, err
		}
		match := LinkMatch{Value: value, Label: value, Description: title}
		if showTitle && title != "" {
			match.Label, match.Description = title, value
		}
		results = append(results, match)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, tx.Commit()
}
