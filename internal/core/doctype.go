package core

import "embed"

//go:embed doctype/*/*.json
var definitions embed.FS

//go:embed geo/languages.csv
var languageData embed.FS

// ManagedCoreDefinitions returns the bounded Core models needed by System Settings.
func ManagedCoreDefinitions() ([][]byte, []byte, error) {
	language, err := definitions.ReadFile("doctype/language/language.json")
	if err != nil {
		return nil, nil, err
	}
	settings, err := definitions.ReadFile("doctype/system_settings/system_settings.json")
	if err != nil {
		return nil, nil, err
	}
	csv, err := languageData.ReadFile("geo/languages.csv")
	return [][]byte{language, settings}, csv, err
}

// PermissionDocTypes returns the permission-related definitions in dependency
// order, following the relevant part of Frappe's model sync install sequence.
func PermissionDocTypes() ([][]byte, error) {
	var result [][]byte
	for _, name := range []string{"docperm", "role", "has_role", "doctype", "user", "docshare", "custom_docperm", "user_permission"} {
		data, err := definitions.ReadFile("doctype/" + name + "/" + name + ".json")
		if err != nil {
			return nil, err
		}
		result = append(result, data)
	}
	return result, nil
}

// IsPermissionDocType identifies framework models maintained through their
// schema or permission administration operations.
func IsPermissionDocType(name string) bool {
	switch name {
	case "DocType", "DocField", "DocPerm", "Role", "Has Role", "User", "Custom DocPerm", "User Permission", "DocShare":
		return true
	}
	return false
}

// DocPermColumns lists the permission fields shared by DocPerm and Custom DocPerm.
const DocPermColumns = `"role", "permlevel", "if_owner", "read", "write", "create", "delete",
	"submit", "cancel", "amend", "report", "export", "import", "share", "print", "email", "select", "mask"`
