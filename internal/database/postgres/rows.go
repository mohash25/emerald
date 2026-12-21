package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrInvalidRow reports a column value that cannot be represented in a document.
var ErrInvalidRow = errors.New("invalid document row")

// QueryRows scans a full-row query into maps keyed by returned column names.
// The caller supplies a query with quoted identifiers and separate bound values.
func QueryRows(ctx context.Context, tx *sql.Tx, doctype, query string, args ...any) ([]map[string]any, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query %q: %w", doctype, err)
	}
	defer rows.Close()

	columns, err := rows.ColumnTypes()
	if err != nil {
		return nil, fmt.Errorf("read columns for %q: %w", doctype, err)
	}
	// SELECT * determines the shape at execution time. Reuse the scan
	// destinations across rows and copy their values into a new map each time.
	values := make([]any, len(columns))
	destinations := make([]any, len(columns))
	for index := range values {
		destinations[index] = &values[index]
	}
	result := make([]map[string]any, 0)
	for rows.Next() {
		if err := rows.Scan(destinations...); err != nil {
			return nil, fmt.Errorf("scan %q: %w", doctype, err)
		}
		row := make(map[string]any, len(columns)+1)
		for index, column := range columns {
			value, err := decodeValue(column.DatabaseTypeName(), values[index])
			if err != nil {
				return nil, fmt.Errorf("%w: decode %q field %q: %w", ErrInvalidRow, doctype, column.Name(), err)
			}
			row[column.Name()] = value
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read %q rows: %w", doctype, err)
	}
	return result, nil
}

// decodeValue converts PostgreSQL values while preserving exact JSON and numeric values.
func decodeValue(columnType string, value any) (any, error) {
	switch columnType {
	case "JSON", "JSONB":
		if data, ok := value.([]byte); ok {
			decoder := json.NewDecoder(bytes.NewReader(data))
			// Keep nested numbers exact, including integers beyond float64 precision.
			decoder.UseNumber()
			var decoded any
			err := decoder.Decode(&decoded)
			return decoded, err
		}
	case "NUMERIC":
		// pgx returns exact decimal text. Finite values can be represented
		// as JSON numbers without a floating-point conversion.
		if number, ok := value.(string); ok && json.Valid([]byte(number)) {
			return json.Number(number), nil
		}
	case "DATE":
		if date, ok := value.(time.Time); ok {
			return date.Format(time.DateOnly), nil
		}
	}
	return value, nil
}
