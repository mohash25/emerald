// Package metadata handles Frappe DocType definitions and site metadata.
//
// ParseDocType reads raw JSON and preserves source properties, including the
// fields array and the separate field_order property. LoadDocType reads base
// metadata from the site's DocType and DocField rows in the caller's database
// transaction. Its results describe child tables and field permission levels.
package metadata
