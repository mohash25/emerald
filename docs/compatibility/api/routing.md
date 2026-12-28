# M3 Gin host routing

[Evidence index](../../COMPATIBILITY.md)

Gin v1.12.0 mounts the named resource handler. The site comes from the
configured HTTP host and authentication runs for that site. The integration
test uses two disposable PostgreSQL databases with the same ToDo name and
distinct descriptions. It verifies the returned site data, host normalization,
unknown-host 404, rejection of a credential for another site, and rejection
of site overrides through request headers.

The allowed, missing and denied ToDo responses match the saved pinned
Frappe observations for HTTP status, error type, and status and priority on
success. The native M1-B fixture independently exercised two hosts with
distinct records at the same name and a 404 for an unknown host. The Gin
test injects the authenticator and uses the configured HTTP host as its site
selector. Production session and token behavior is outside this comparison.

Run the two-site test with `go test -v ./internal/web`. Set
`EMERALD_M3_TEST_DSN` and `EMERALD_M3_SITE_B_DSN` to two disposable databases
and `EMERALD_M3_FRAPPE_OBSERVATIONS` to the saved ToDo observations to replay
the reference comparison.
