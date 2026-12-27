package document

import (
	"encoding/json"
	"testing"

	"emerald/internal/metadata"
)

func TestParseFieldValueAllowsEmptySelect(t *testing.T) {
	value, err := parseFieldValue(metadata.StoredField{Type: "Select", Options: "One\nTwo"}, json.RawMessage(`""`))
	if err != nil || value != "" {
		t.Fatalf("empty Select: value=%#v err=%v", value, err)
	}
}
