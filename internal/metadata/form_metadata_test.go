package metadata

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// TestFormMetadataKeepsScriptsOutOfDeskResponse verifies that the rendered metadata excludes executable source properties.
func TestFormMetadataKeepsScriptsOutOfDeskResponse(t *testing.T) {
	form, err := buildFormMetadata("Demo Form", []byte(`{
		"doctype":"DocType","name":"Demo Form",
		"__js":"executable marker","__custom_js":"executable marker",
		"field_order":["second","first"],
		"fields":[
			{"fieldname":"first","fieldtype":"Data","label":"<b>First</b>","depends_on":"eval:executable marker"},
			{"fieldname":"second","fieldtype":"Data","label":"Second","mask":1},
			{"fieldname":"last","fieldtype":"Data","label":"Last"}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(form.Fields) != 3 || form.Fields[0].FieldName != "second" || form.Fields[1].Label != "&lt;b&gt;First&lt;/b&gt;" ||
		form.Fields[2].FieldName != "last" || len(form.MaskedFields) != 1 || form.MaskedFields[0] != "second" {
		t.Fatalf("unexpected form: %+v", form)
	}
	encoded, err := json.Marshal(form)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "executable marker") {
		t.Fatalf("executable metadata reached the Desk response: %s", encoded)
	}
}

// TestFormMetadataRejectsReservedClientKeys checks the key restrictions required by the browser metadata projection.
func TestFormMetadataRejectsReservedClientKeys(t *testing.T) {
	_, err := buildFormMetadata("Demo Form", []byte(`{"doctype":"DocType","name":"Demo Form","fields":[
		{"fieldname":"__proto__","fieldtype":"Data","label":"Reserved"}
	]}`))
	if !errors.Is(err, ErrInvalidMetadata) {
		t.Fatalf("reserved field: %v", err)
	}
}

func TestBuildSingleFormMetadata(t *testing.T) {
	form, err := buildFormMetadata("System Settings", []byte(`{
"doctype":"DocType","name":"System Settings","issingle":1,
"fields":[{"fieldname":"session_expiry","fieldtype":"Data","label":"Expiry"}]
}`))
	if err != nil {
		t.Fatal(err)
	}
	if form.IsSingle != 1 || len(form.Fields) != 1 || form.Fields[0].FieldName != "session_expiry" {
		t.Fatalf("Single form metadata: %#v", form)
	}
}
