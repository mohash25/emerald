// Package permission evaluates site-local role grants for document access.
//
// [NewEngine] binds to a site after schema startup. Its read, list, form and
// write policies use the caller's transaction. The document package loads
// records and applies the resulting field access before returning them.
//
// [Engine.Settings] and [Engine.SaveSettings] are the administration entry
// points. Saved custom rules override the base permission rows for that
// DocType while preserving its source definition.
package permission
