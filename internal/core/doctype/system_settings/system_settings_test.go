package system_settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"emerald/internal/document"
)

func TestSettingsControllerValidationAndToggle(t *testing.T) {
	controller := Controller{}
	base := document.Document{"session_expiry": "170:00", "enable_password_policy": int64(1), "minimum_password_score": "2"}
	for _, expiry := range []string{"00:00", "0:00", "000:00", "nope", "1:2:3"} {
		_, err := controller.PrepareSave(context.Background(), (*sql.Tx)(nil), base, nil, map[string]json.RawMessage{"session_expiry": json.RawMessage(`"` + expiry + `"`)})
		if !errors.Is(err, document.ErrValidation) {
			t.Fatalf("expiry %q: got %v", expiry, err)
		}
	}
	for _, expiry := range []string{"", "01:60", "999:99", ":1"} {
		if _, err := controller.PrepareSave(context.Background(), (*sql.Tx)(nil), base, nil, map[string]json.RawMessage{"session_expiry": json.RawMessage(`"` + expiry + `"`)}); err != nil {
			t.Fatalf("expiry %q: got %v", expiry, err)
		}
	}
	for _, score := range []string{"0", "5", "x"} {
		_, err := controller.PrepareSave(context.Background(), (*sql.Tx)(nil), base, nil, map[string]json.RawMessage{"minimum_password_score": json.RawMessage(`"` + score + `"`)})
		if !errors.Is(err, document.ErrValidation) {
			t.Fatalf("score %q: got %v", score, err)
		}
	}
	input := map[string]json.RawMessage{"enable_password_policy": json.RawMessage("false")}
	hooks, err := controller.PrepareSave(context.Background(), (*sql.Tx)(nil), base, nil, input)
	if err != nil {
		t.Fatal(err)
	}
	if string(input["minimum_password_score"]) != `""` || hooks.AfterSave != nil {
		t.Fatalf("disabled policy score/hooks: %s %#v", input["minimum_password_score"], hooks)
	}
}

// TestSettingsControllerKeepsScoreForTruthyJSONRepresentations checks parsed form values.
func TestSettingsControllerKeepsScoreForTruthyJSONRepresentations(t *testing.T) {
	controller := Controller{}
	base := document.Document{"session_expiry": "170:00", "enable_password_policy": int64(1), "minimum_password_score": "2"}
	for _, value := range []string{`"1"`, `1`, `true`} {
		input := map[string]json.RawMessage{"enable_password_policy": json.RawMessage(value)}
		if _, err := controller.PrepareSave(context.Background(), (*sql.Tx)(nil), base, nil, input); err != nil {
			t.Fatalf("enabled value %s: %v", value, err)
		}
		if _, cleared := input["minimum_password_score"]; cleared {
			t.Fatalf("enabled value %s cleared the score", value)
		}
	}
}
