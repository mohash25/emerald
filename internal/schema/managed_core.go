package schema

import (
	"context"
	"encoding/csv"
	"fmt"
	"strings"

	"emerald/internal/core"
)

// BootstrapManagedCore installs the Core definitions used by managed-site Desk settings.
func (syncer *Synchronizer) BootstrapManagedCore(ctx context.Context) error {
	definitions, languageCSV, err := core.ManagedCoreDefinitions()
	if err != nil {
		return err
	}
	for _, source := range definitions {
		definition, err := parseDocTypeDefinition(source, true)
		if err != nil {
			return err
		}
		if err := syncer.sync(ctx, definition, nil); err != nil {
			return err
		}
	}
	rows, err := csv.NewReader(strings.NewReader(string(languageCSV))).ReadAll()
	if err != nil || len(rows) < 2 {
		return fmt.Errorf("read embedded language catalog: %w", err)
	}
	tx, err := syncer.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, row := range rows[1:] {
		if len(row) != 3 || row[0] == "" {
			return fmt.Errorf("invalid embedded language row")
		}
		enabled := 0
		if row[2] == "1" {
			enabled = 1
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO "tabLanguage" ("name", "language_code", "language_name", "enabled") VALUES ($1, $1, $2, $3) ON CONFLICT ("name") DO NOTHING`, row[0], row[1], enabled); err != nil {
			return fmt.Errorf("seed managed Language %q: %w", row[0], err)
		}
	}
	return tx.Commit()
}
