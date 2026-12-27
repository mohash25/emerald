package schema

import (
	"encoding/json"
	"fmt"
	"strings"

	"emerald/internal/core"
	"emerald/internal/database/postgres"
	"emerald/internal/metadata"
)

type definition struct {
	name       string
	table      string
	source     string
	fields     []metadata.StoredField
	columns    []column
	indexes    []fieldIndex
	child      bool
	single     bool
	titleField string
}

type sourceDocType struct {
	Doctype       string `json:"doctype"`
	Name          string `json:"name"`
	Autoname      string `json:"autoname"`
	IsChild       int    `json:"istable"`
	Single        int    `json:"issingle"`
	Virtual       int    `json:"is_virtual"`
	IsTree        int    `json:"is_tree"`
	TrackSeen     int    `json:"track_seen"`
	IsSubmittable int    `json:"is_submittable"`
	TitleField    string `json:"title_field"`
}

type sourceField struct {
	Name        string          `json:"fieldname"`
	Type        string          `json:"fieldtype"`
	Options     string          `json:"options"`
	PermLevel   int             `json:"permlevel"`
	Masked      int             `json:"mask"`
	Virtual     int             `json:"is_virtual"`
	Unique      int             `json:"unique"`
	Indexed     int             `json:"search_index"`
	NotNullable int             `json:"not_nullable"`
	Length      int             `json:"length"`
	Precision   json.RawMessage `json:"precision"`
	Default     json.RawMessage `json:"default"`
}

// parseDefinition validates an application DocType definition for the supported schema subset.
func parseDefinition(data []byte) (definition, error) {
	return parseDocTypeDefinition(data, false)
}

// parseDocTypeDefinition derives validated table and column definitions from raw metadata.
func parseDocTypeDefinition(data []byte, builtIn bool) (definition, error) {
	raw, err := metadata.ParseDocType(data)
	if err != nil {
		return definition{}, err
	}
	fields, err := raw.Fields()
	if err != nil {
		return definition{}, err
	}
	source, err := raw.Encode()
	if err != nil {
		return definition{}, err
	}

	var header sourceDocType
	if err := json.Unmarshal(source, &header); err != nil {
		return definition{}, fmt.Errorf("decode DocType header: %w", err)
	}
	if header.Doctype != "DocType" || header.Name == "" || strings.TrimSpace(header.Name) != header.Name {
		return definition{}, fmt.Errorf("%w: expected a named DocType", metadata.ErrInvalidMetadata)
	}
	if header.Name == "Singles" && header.Single == 0 {
		return definition{}, fmt.Errorf("%w: %q is reserved for Single storage", ErrUnsupportedSchema, header.Name)
	}
	if header.Single != 0 {
		if header.Single != 1 || header.IsChild != 0 || header.Virtual != 0 || header.IsTree != 0 ||
			header.TrackSeen != 0 || header.IsSubmittable != 0 ||
			header.Autoname == "UUID" || header.Autoname == "autoincrement" ||
			(!builtIn && core.IsPermissionDocType(header.Name)) {
			return definition{}, fmt.Errorf("%w: unsupported Single configuration for %q", ErrUnsupportedSchema, header.Name)
		}
	} else if header.Virtual != 0 || header.IsTree != 0 || header.TrackSeen != 0 ||
		header.Autoname == "UUID" || header.Autoname == "autoincrement" ||
		(!builtIn && core.IsPermissionDocType(header.Name)) {
		return definition{}, fmt.Errorf("%w: unsupported table configuration for %q", ErrUnsupportedSchema, header.Name)
	}
	table, err := postgres.QuoteIdentifier("tab" + header.Name)
	if err != nil {
		return definition{}, fmt.Errorf("%w: DocType %q: %v", metadata.ErrInvalidMetadata, header.Name, err)
	}

	result := definition{
		name: header.Name, table: table, source: string(source), child: header.IsChild == 1,
		single: header.Single == 1, titleField: header.TitleField,
	}
	if !result.single {
		result.columns = append(result.columns, defaultColumns[:]...)
		if result.child {
			for _, name := range []string{"parent", "parenttype", "parentfield"} {
				result.columns = append(result.columns, column{name: name, identifier: `"` + name + `"`, columnType: columnType{sqlType: "character varying(140)"}})
			}
		}
	}
	// A source field must have its own name so it cannot override a standard
	// column or acquire a second permission level through another DocField.
	seen := map[string]bool{"doctype": true, "parent": true, "parenttype": true, "parentfield": true}
	if builtIn && header.Name == "Custom DocPerm" {
		delete(seen, "parent")
	}
	for _, col := range defaultColumns {
		seen[col.name] = true
	}
	for i, value := range fields {
		var field sourceField
		if err := json.Unmarshal(value, &field); err != nil {
			return definition{}, fmt.Errorf("decode DocType field %d: %w", i+1, err)
		}
		if field.Name == "" || strings.TrimSpace(field.Name) != field.Name || seen[field.Name] || field.PermLevel < 0 {
			return definition{}, fmt.Errorf("%w: invalid or repeated field %q", metadata.ErrInvalidMetadata, field.Name)
		}
		identifier, err := postgres.QuoteIdentifier(field.Name)
		if err != nil {
			return definition{}, fmt.Errorf("%w: field %q: %v", metadata.ErrInvalidMetadata, field.Name, err)
		}
		seen[field.Name] = true
		storedField := metadata.StoredField{
			Name: field.Name, Type: field.Type, Options: field.Options, PermLevel: field.PermLevel, Masked: field.Masked != 0,
		}
		if result.single && len(field.Default) > 0 {
			storedField.Default = append(json.RawMessage(nil), field.Default...)
		}
		result.fields = append(result.fields, storedField)

		if field.Virtual != 0 || field.NotNullable != 0 || field.Length != 0 || isConfigured(field.Precision) ||
			(!result.single && (field.Unique != 0 || (!builtIn && field.Indexed != 0) || (!builtIn && isConfigured(field.Default)))) {
			return definition{}, fmt.Errorf("%w: options on field %q", ErrUnsupportedSchema, field.Name)
		}
		if result.single {
			if storedField.IsTable() {
				return definition{}, fmt.Errorf("%w: Single field %q cannot be a table", ErrUnsupportedSchema, field.Name)
			}
			if storedField.IsLayout() || storedField.IsNoValueField() {
				continue
			}
			if field.Type == "Link" && strings.TrimSpace(field.Options) == "" {
				return definition{}, fmt.Errorf("%w: Link field %q requires a target DocType", ErrUnsupportedSchema, field.Name)
			}
			if !storedField.IsDataField() {
				return definition{}, fmt.Errorf("%w: field %q has type %q", ErrUnsupportedSchema, field.Name, field.Type)
			}
			continue
		}
		if storedField.IsLayout() || (field.Type == "Table" && !result.child && field.Options != "") ||
			(builtIn && header.Name == "User" && field.Name == "new_password" && field.Type == "Password") {
			continue
		}
		if field.Type == "Link" && strings.TrimSpace(field.Options) == "" {
			return definition{}, fmt.Errorf("%w: Link field %q requires a target DocType", ErrUnsupportedSchema, field.Name)
		}
		sqlType, ok := columnTypes[field.Type]
		if builtIn && field.Type == "Dynamic Link" {
			sqlType, ok = columnTypes["Link"]
		}
		if builtIn && field.Type == "Check" && string(field.Default) == `"1"` {
			sqlType.constraints = " NOT NULL DEFAULT 1"
		}
		if !ok {
			return definition{}, fmt.Errorf("%w: field %q has type %q", ErrUnsupportedSchema, field.Name, field.Type)
		}
		result.columns = append(result.columns, column{name: field.Name, identifier: identifier, columnType: sqlType})
		if field.Indexed != 0 && sqlType.sqlType != "text" {
			index, err := postgres.QuoteIdentifier(header.Name + "_" + field.Name + "_index")
			if err != nil {
				return definition{}, err
			}
			result.indexes = append(result.indexes, fieldIndex{name: index, column: identifier})
		}
	}
	return result, nil
}

// isConfigured distinguishes an explicitly set metadata option from an absent, null, or empty value.
func isConfigured(value json.RawMessage) bool {
	switch string(value) {
	case "", "null", `""`:
		return false
	default:
		return true
	}
}
