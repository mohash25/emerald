# M2 raw DocType evidence

[Evidence index](../../COMPATIBILITY.md)

The source-backed test round-trips the pinned Frappe
`frappe/desk/doctype/todo/todo.json`. Its `fields` array and `field_order` place
`allocated_to` differently. Emerald preserves both arrays independently.
The synthetic case also checks unknown top-level and nested field properties,
missing and null values, and numbers that exceed floating-point precision.
Formatting and JSON object-key order may change. This test covers the on-disk
definition. Effective metadata and runtime parity have their own acceptance
checks.

Run the source-backed test from the repository root after verifying the frozen
source:

```sh
EMERALD_M2_TODO_JSON="$PWD/reference/frappe/frappe/desk/doctype/todo/todo.json" go test ./...
```
