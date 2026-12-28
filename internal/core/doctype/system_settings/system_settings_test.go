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

// TestLoginAttemptClearAfterCommit checks the effective value and transaction boundary.
func TestLoginAttemptClearAfterCommit(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		savedLimit, savedDelay int32
		commit                 bool
		want                   int
	}{
		{"unchanged", 10, 60, true, 0}, {"rollback limit", 1, 60, false, 0},
		{"limit changed", 1, 60, true, 1}, {"disabled", 0, 60, true, 1},
		{"delay changed", 10, 12, true, 1}, {"delay rollback", 10, 12, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			controller := Controller{ClearLoginAttempts: func(context.Context) { calls++ }}
			hooks, err := controller.PrepareSave(t.Context(), nil, document.Document{"allow_consecutive_login_attempts": int64(10), "allow_login_after_fail": int64(60)}, nil, map[string]json.RawMessage{})
			if err != nil {
				t.Fatal(err)
			}
			if err := hooks.AfterSave(document.Document{"allow_consecutive_login_attempts": tc.savedLimit, "allow_login_after_fail": tc.savedDelay}); err != nil {
				t.Fatal(err)
			}
			if calls != 0 {
				t.Fatal("cleared before commit")
			}
			if tc.commit {
				hooks.AfterCommit()
			}
			if calls != tc.want {
				t.Fatalf("cleared %d times, want %d", calls, tc.want)
			}
		})
	}
}
