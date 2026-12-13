package postgres

import (
	"errors"
	"strings"
)

// QuoteIdentifier rejects names PostgreSQL would truncate. Embedded quotes
// are escaped so the complete name stays inside one identifier.
func QuoteIdentifier(identifier string) (string, error) {
	if identifier == "" || strings.IndexByte(identifier, 0) >= 0 || len(identifier) > 63 {
		return "", errors.New("PostgreSQL identifier must contain 1 to 63 non-NUL bytes")
	}
	return "\"" + strings.ReplaceAll(identifier, "\"", "\"\"") + "\"", nil
}
