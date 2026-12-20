package document

import (
	"fmt"
	"slices"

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
