package metadata

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
)

var (
	formDocTypeName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_ -]*$`)
	formFieldName   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// FormDocType is the passive metadata a Desk client uses to build a regular
// DocType form. Source properties such as executable client assets stay in
// the raw catalog and are outside this response.
type FormDocType struct {
	Doctype         string           `json:"doctype"`
	Name            string           `json:"name"`
	Module          string           `json:"module,omitempty"`
	Autoname        string           `json:"autoname,omitempty"`
	TitleField      string           `json:"title_field,omitempty"`
	SortField       string           `json:"sort_field,omitempty"`
	SortOrder       string           `json:"sort_order,omitempty"`
	Custom          int              `json:"custom"`
	IsTable         int              `json:"istable"`
	IsSingle        int              `json:"issingle"`
	IsVirtual       int              `json:"is_virtual"`
	IsSubmittable   int              `json:"is_submittable"`
	Fields          []FormField      `json:"fields"`
	Permissions     []FormPermission `json:"permissions"`
	Actions         []struct{}       `json:"actions"`
	Links           []struct{}       `json:"links"`
	States          []struct{}       `json:"states"`
	MaskedFields    []string         `json:"masked_fields"`
	WritePermLevels []int            `json:"emerald_write_permlevels,omitempty"`
}

// FormChild is the DocType relationship used by the Desk client's model cache.
type FormChild struct {
	Doctype     string `json:"doctype"`
	Name        string `json:"name"`
	Parent      string `json:"parent"`
	ParentType  string `json:"parenttype"`
	ParentField string `json:"parentfield"`
	Index       int    `json:"idx"`
}

// FormField contains a DocField's supported presentation and input properties.
type FormField struct {
	FormChild
	FieldName   string          `json:"fieldname"`
	FieldType   string          `json:"fieldtype"`
	Label       string          `json:"label"`
	Description string          `json:"description,omitempty"`
	Options     string          `json:"options,omitempty"`
	Default     json.RawMessage `json:"default,omitempty"`
	Required    int             `json:"reqd"`
	ReadOnly    int             `json:"read_only"`
	SetOnlyOnce int             `json:"set_only_once,omitempty"`
	Hidden      int             `json:"hidden"`
	InListView  int             `json:"in_list_view"`
	PermLevel   int             `json:"permlevel"`
	Mask        int             `json:"mask"`
}

// FormPermission describes the base role entries used as form metadata.
// Its values do not grant access to an Emerald operation.
type FormPermission struct {
	FormChild
	Role      string `json:"role"`
	PermLevel int    `json:"permlevel"`
	Read      int    `json:"read"`
	Write     int    `json:"write"`
	Create    int    `json:"create"`
	IfOwner   int    `json:"if_owner"`
}

// buildFormMetadata builds the passive Desk metadata for a regular parent form.
func buildFormMetadata(name string, data []byte) (FormDocType, error) {
	return decodeFormMetadata(name, data, false)
}

// decodeFormMetadata projects only supported Desk metadata and verifies the parent or child shape.
func decodeFormMetadata(name string, data []byte, child bool) (FormDocType, error) {
	var source struct {
		FormDocType
		FieldOrder []string `json:"field_order"`
	}
	if err := json.Unmarshal(data, &source); err != nil {
		return FormDocType{}, fmt.Errorf("%w: %w", ErrInvalidMetadata, err)
	}
	form := source.FormDocType
	if form.Name != name || form.Doctype != "DocType" || form.Fields == nil {
		return FormDocType{}, ErrInvalidMetadata
	}
	if (form.IsTable != 0) != child || (child && form.IsSingle != 0) || form.IsVirtual != 0 || form.IsSubmittable != 0 {
		return FormDocType{}, ErrUnsupportedForm
	}

	ordered, err := orderFormFields(form.Fields, source.FieldOrder)
	if err != nil {
		return FormDocType{}, err
	}
	form.Fields = ordered
	if form.SortField == "" {
		form.SortField = "creation"
	}
	if form.SortOrder == "" {
		form.SortOrder = "DESC"
	}
	form.MaskedFields = []string{}
	for i := range form.Fields {
		field := &form.Fields[i]
		field.FormChild = formChild(name, "fields", "DocField", i)
		field.Name = name + ":fields:" + field.FieldName
		// Pinned Desk inserts these properties as HTML. Serve the text
		// with markup escaped until richer descriptions are supported.
		field.Label = html.EscapeString(field.Label)
		field.Description = html.EscapeString(field.Description)
		if field.Mask != 0 {
			form.MaskedFields = append(form.MaskedFields, field.FieldName)
		}
	}

	// Generate stable child identities from the addressed catalog. Display
	// order and role entries never overwrite identity values from this site.
	for i := range form.Permissions {
		form.Permissions[i].FormChild = formChild(name, "permissions", "DocPerm", i)
	}
	if form.Permissions == nil {
		form.Permissions = []FormPermission{}
	}
	form.Actions, form.Links, form.States = []struct{}{}, []struct{}{}, []struct{}{}
	return form, nil
}

// orderFormFields applies the declared form order while checking field references.
func orderFormFields(fields []FormField, order []string) ([]FormField, error) {
	index := make(map[string]int, len(fields))
	for i, field := range fields {
		if !formFieldName.MatchString(field.FieldName) || reservedFormName(field.FieldName) {
			return nil, ErrInvalidMetadata
		}
		if _, exists := index[field.FieldName]; exists {
			return nil, ErrInvalidMetadata
		}
		if field.FieldType == "Table MultiSelect" || (field.FieldType == "Table" && !safeFormName(field.Options)) {
			return nil, ErrUnsupportedForm
		}
		index[field.FieldName] = i
	}

	// Frappe prepares imported definitions by placing fields named in
	// field_order first, then appending remaining fields in source order.
	result := make([]FormField, 0, len(fields))
	included := make(map[string]bool, len(fields))
	for _, name := range order {
		if i, ok := index[name]; ok && !included[name] {
			result = append(result, fields[i])
			included[name] = true
		}
	}
	for _, field := range fields {
		if !included[field.FieldName] {
			result = append(result, field)
		}
	}
	return result, nil
}

// formChild sets the parent and position properties of a form metadata child row.
func formChild(parent, parentField, doctype string, index int) FormChild {
	return FormChild{
		Doctype: doctype, Name: fmt.Sprintf("%s:%s:%d", parent, parentField, index+1),
		Parent: parent, ParentType: "DocType", ParentField: parentField, Index: index + 1,
	}
}

// safeFormName checks the supported DocType name shape and excludes reserved client keys.
func safeFormName(name string) bool {
	return formDocTypeName.MatchString(name) && !reservedFormName(name)
}

// Desk keys its client-side objects by these names.
func reservedFormName(name string) bool {
	return name == "__proto__" || name == "constructor" || name == "prototype"
}
