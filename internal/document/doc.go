// Package document loads named Frappe documents from a site's database.
//
// Reader.GetDoc follows the stored-record path of Frappe's get_doc and
// Document.load_from_db. It resolves the DocType, loads the complete row,
// and attaches ordered child documents in the same read-only snapshot.
//
// Reader.Read follows the client sequence in frappe/desk/form/load.py.
// It checks the actor's record access on the complete document, then applies
// field permissions to the parent and its children before returning it.
package document
