package document

import (
	"fmt"
	"slices"
	"strings"

	"emerald/internal/database/postgres"
)

// RecordRestrictions lists allowed names for specific stored Link fields.
// A record must satisfy each restriction. Several values on a field are
// alternatives. An empty Link can remain visible when AllowEmpty is true.
type RecordRestrictions []FieldRestriction

// FieldRestriction bounds a stored Link or the record name.
type FieldRestriction struct {
	Field      string
	Values     []string
	AllowEmpty bool
}

// Allows checks the same restrictions used by the list query against a document.
func (restrictions RecordRestrictions) Allows(doc Document) bool {
	for _, restriction := range restrictions {
		value, _ := doc[restriction.Field].(string)
		if !(restriction.AllowEmpty && value == "") && !slices.Contains(restriction.Values, value) {
			return false
		}
	}
	return true
}

// appendPredicates is shared by queries so list and Link lookup apply the
// same bounds before paging. Identifiers are quoted and values are bound.
func (restrictions RecordRestrictions) appendPredicates(conditions []string, args []any) ([]string, []any, error) {
	for _, restriction := range restrictions {
		column, err := postgres.QuoteIdentifier(restriction.Field)
		if err != nil {
			return nil, nil, err
		}
		args = append(args, restriction.Values)
		predicate := fmt.Sprintf("%s = ANY($%d::text[])", column, len(args))
		if restriction.AllowEmpty {
			predicate = "(" + predicate + " OR COALESCE(" + column + ", '') = '')"
		}
		conditions = append(conditions, predicate)
	}
	return conditions, args, nil
}

// appendPredicates groups the normal visibility predicates before OR-ing in
// explicit shares. Callers still AND the result with their search conditions.
func (access ListAccess) appendPredicates(args []any, actor string) ([]string, []any, error) {
	conditions, args, err := access.visibilityPredicates(args, actor)
	if err == nil && len(access.ExcludedNames) > 0 {
		args = append(args, access.ExcludedNames)
		conditions = append(conditions, fmt.Sprintf(`NOT ("name" = ANY($%d::text[]))`, len(args)))
	}
	return conditions, args, err
}

// visibilityPredicates builds the ordinary record and share predicates.
func (access ListAccess) visibilityPredicates(args []any, actor string) ([]string, []any, error) {
	if access.SharedOnly {
		// With no ordinary query grant, only documents named by a share
		// enter the result set.
		args = append(args, access.SharedNames)
		return []string{fmt.Sprintf(`"name" = ANY($%d::text[])`, len(args))}, args, nil
	}
	var conditions []string
	if access.OwnerOnly {
		args = append(args, actor)
		conditions = append(conditions, fmt.Sprintf(`"owner" = $%d`, len(args)))
	}
	conditions, args, err := access.Restrictions.appendPredicates(conditions, args)
	// An unrestricted role already covers the share rows.
	if err != nil || len(access.SharedNames) == 0 || len(conditions) == 0 {
		return conditions, args, err
	}
	args = append(args, access.SharedNames)
	return []string{fmt.Sprintf(`((%s) OR "name" = ANY($%d::text[]))`, strings.Join(conditions, " AND "), len(args))}, args, nil
}
