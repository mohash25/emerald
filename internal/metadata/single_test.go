package metadata

import (
	"encoding/json"
	"testing"
	"time"
)

func TestSingleDocumentDefaults(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		field      StoredField
		titleField string
		actor      string
		want       any
	}{
		{"check absent", StoredField{Name: "enabled", Type: "Check"}, "", "", int64(0)},
		{"int absent", StoredField{Name: "limit", Type: "Int"}, "", "", nil},
		{"select first option", StoredField{Name: "mode", Type: "Select", Options: "\nOne\nTwo"}, "", "", ""},
		{"check default", StoredField{Name: "enabled", Type: "Check", Default: json.RawMessage(`"1"`)}, "", "", int64(1)},
		{"int default", StoredField{Name: "limit", Type: "Int", Default: json.RawMessage(`"5"`)}, "", "", int64(5)},
		{"currency default", StoredField{Name: "amount", Type: "Currency", Default: json.RawMessage(`"12.5"`)}, "", "", json.Number("12.5")},
		{"json default", StoredField{Name: "config", Type: "JSON", Default: json.RawMessage(`"{\"a\":1}"`)}, "", "", map[string]any{"a": json.Number("1")}},
		{"title skips static default", StoredField{Name: "title", Type: "Data", Default: json.RawMessage(`"Default"`)}, "title", "", nil},
		{"user default", StoredField{Name: "owner", Type: "Data", Default: json.RawMessage(`"__user"`)}, "", "reader", "reader"},
		{"today default", StoredField{Name: "date", Type: "Date", Default: json.RawMessage(`"Today"`)}, "", "", "2026-12-27"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := SingleDocumentDefault(test.field, test.titleField, test.actor, now)
			if err != nil {
				t.Fatal(err)
			}
			if test.want == nil {
				if got != nil {
					t.Fatalf("got %#v, want nil", got)
				}
				return
			}
			if number, ok := test.want.(json.Number); ok {
				if actual, ok := got.(json.Number); !ok || actual != number {
					t.Fatalf("got %#v, want %v", got, number)
				}
				return
			}
			if object, ok := test.want.(map[string]any); ok {
				actual, ok := got.(map[string]any)
				if !ok || actual["a"] != object["a"] {
					t.Fatalf("got %#v, want %#v", got, object)
				}
				return
			}
			if got != test.want {
				t.Fatalf("got %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestSingleStoredDefaultsAndParsing(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		field StoredField
		want  string
	}{
		{StoredField{Name: "flag", Type: "Check"}, "0"},
		{StoredField{Name: "limit", Type: "Int"}, "0"},
		{StoredField{Name: "amount", Type: "Currency"}, "0.0"},
		{StoredField{Name: "title", Type: "Data"}, ""},
	} {
		got, err := SingleStoredDefault(test.field, "", "", now)
		if err != nil {
			t.Fatal(err)
		}
		if test.want == "" {
			if got != nil {
				t.Fatalf("%s: got %#v, want nil", test.field.Name, *got)
			}
			continue
		}
		if got == nil || *got != test.want {
			t.Fatalf("%s: got %#v, want %q", test.field.Name, got, test.want)
		}
	}

	flag := "true"
	if value, err := ParseSingleStoredValue(StoredField{Name: "flag", Type: "Check"}, &flag); err != nil || value != int64(0) {
		t.Fatalf("check parse: %#v, %v", value, err)
	}
	checkValue := "2"
	if value, err := ParseSingleStoredValue(StoredField{Name: "flag", Type: "Check"}, &checkValue); err != nil || value != int64(2) {
		t.Fatalf("check integer parse: %#v, %v", value, err)
	}
	empty := ""
	if value, err := ParseSingleStoredValue(StoredField{Name: "limit", Type: "Int"}, &empty); err != nil || value != int64(0) {
		t.Fatalf("int parse: %#v, %v", value, err)
	}
	amount := "900719925474.123456789"
	if value, err := ParseSingleStoredValue(StoredField{Name: "amount", Type: "Currency"}, &amount); err != nil || value != json.Number(amount) {
		t.Fatalf("currency parse: %#v, %v", value, err)
	}
	payload := `{"exact":9007199254740993}`
	value, err := ParseSingleStoredValue(StoredField{Name: "payload", Type: "JSON"}, &payload)
	if err != nil || value != payload {
		t.Fatalf("JSON parse: %#v, %v", value, err)
	}
	malformed := `{"broken"`
	if value, err := ParseSingleStoredValue(StoredField{Name: "payload", Type: "JSON"}, &malformed); err != nil || value != malformed {
		t.Fatalf("malformed JSON remains text: %#v, %v", value, err)
	}
	for _, typeName := range []string{"Long Int", "Duration"} {
		stored := "00042.00"
		if value, err := ParseSingleStoredValue(StoredField{Name: "stored", Type: typeName}, &stored); err != nil || value != stored {
			t.Errorf("%s remains text: %#v, %v", typeName, value, err)
		}
	}
}
