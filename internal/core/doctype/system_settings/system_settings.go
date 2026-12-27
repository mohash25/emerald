package system_settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"emerald/internal/document"
)

// Controller applies the bounded validation owned by Frappe SystemSettings.validate.
type Controller struct{}

// DocType identifies the Single controlled by this lifecycle implementation.
func (Controller) DocType() string { return "System Settings" }

// PrepareSave validates submitted settings and preserves Frappe's password score toggle behavior.
func (Controller) PrepareSave(ctx context.Context, tx *sql.Tx, current document.Document, _ []int, input map[string]json.RawMessage) (document.SaveHooks, error) {
	settings := map[string]any{"session_expiry": current["session_expiry"], "enable_password_policy": current["enable_password_policy"], "minimum_password_score": current["minimum_password_score"]}
	for _, key := range []string{"session_expiry", "enable_password_policy", "minimum_password_score"} {
		if raw, ok := input[key]; ok {
			var value any
			if err := json.Unmarshal(raw, &value); err != nil {
				return document.SaveHooks{}, document.ErrValidation
			}
			settings[key] = value
		}
	}
	expiry, _ := settings["session_expiry"].(string)
	parts := strings.Split(expiry, ":")
	if expiry != "" && len(parts) != 2 {
		return document.SaveHooks{}, fmt.Errorf("%w: invalid session expiry", document.ErrValidation)
	}
	if expiry != "" && cint(parts[0]) == 0 && cint(parts[1]) == 0 {
		return document.SaveHooks{}, fmt.Errorf("%w: invalid session expiry", document.ErrValidation)
	}
	enabled := passwordPolicyEnabled(settings["enable_password_policy"])
	if !enabled {
		input["minimum_password_score"] = json.RawMessage(`""`)
		return document.SaveHooks{}, nil
	}
	score := fmt.Sprint(settings["minimum_password_score"])
	if score < "1" || score > "4" || len(score) != 1 {
		return document.SaveHooks{}, fmt.Errorf("%w: minimum password score must be 1 through 4", document.ErrValidation)
	}
	return document.SaveHooks{}, nil
}

// cint mirrors Frappe's permissive integer conversion for expiry components.
func cint(value string) int64 {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err == nil {
		return parsed
	}
	parsedFloat, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(parsedFloat) || math.IsInf(parsedFloat, 0) {
		return 0
	}
	return int64(parsedFloat)
}

// passwordPolicyEnabled preserves truthy JSON string and numeric representations accepted by the form parser.
func passwordPolicyEnabled(value any) bool {
	switch value := value.(type) {
	case bool:
		return value
	case string:
		return value == "1"
	case float64:
		return value == 1
	case int64:
		return value == 1
	default:
		return false
	}
}
