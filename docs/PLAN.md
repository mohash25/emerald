# Delivery plan

## Approval state

The modular Go foundation, explicit site/actor/transaction context, coding standard and M1-A image preflight are approved. The user accepted D0 for native reference setup and approved M1-B on the existing bare-metal runtime. The user approved the standalone M1-C test tool and the first raw DocType slice of M2. Detailed feature engines and dependencies need separate decisions.

[Current handoff](STATUS.md) · [Historical milestone plans](archive/milestones.md)

## Emerald roadmap to Frappe framework parity

### Target and approved boundaries

Use Frappe Framework v16.61.0 at
`8b19f8c8e334b48e14ecee7231a1a98774c2ebd5` as the fixed target.
Match behavior at the boundaries users and apps depend on: DocType and app
files, API requests and errors, persisted state, Desk workflows, extension
hooks, background work, and site operations. Emerald ships its own Go/Gin,
PostgreSQL and JavaScript/Goja implementation and its own Desk. ERPNext and
execution of Python applications are outside the approved scope. Record and
obtain approval for any other intentional differences.

This roadmap expands the existing M1–M6 milestones into release gates. It uses
the existing approved stack and leaves pending engine choices to their slices.

### Release gates in dependency order

- [0. Baseline and coverage](gates/00-baseline.md)
- [1. Identity and authorization](gates/01-identity-and-authorization.md)
- [2. Metadata, ORM and lifecycle](gates/02-metadata-orm-and-lifecycle.md)
- [3. Desk and developer workflows](gates/03-desk-and-developer-workflows.md)
- [4. App lifecycle, extensions and background work](gates/04-app-lifecycle.md)
- [5. Remaining framework modules](gates/05-framework-modules.md)
- [6. Operations and parity release](gates/06-operations-and-release.md)

### How to decide that a slice is done

1. Establish the pinned source contract and run a matching fixture on the
   isolated oracle before writing or changing runtime behavior. Capture
   identities, role settings, requests and results with provenance.
2. Compare both runtimes at their public boundaries. Assert status/error
   type, response data and ordering, persisted state, emitted events, and
   failure behavior where applicable. Normalize only explicitly documented
   values such as generated IDs or times. For Desk compare the actions and
   outcomes using the two products' own interfaces.
3. Keep a coverage ledger with missing, source-reviewed, implemented, and
   differential-verified states. Record the exact evidence and scope. A source
   reading, a passing demo or a passing test on only one runtime cannot
   establish parity. Treat failures and unavailable required evidence as open.
4. Run the relevant Emerald checks including disposable PostgreSQL, Chrome,
   isolation, concurrency and upgrade checks. Keep the source freeze and
   prove Emerald can build and run independently of Frappe.
5. Publish milestone evidence and remaining gaps before advancing to the
   next approved slice. A release can claim framework parity only after every
   in-scope capability has a defined acceptance result or an approved,
   published difference.
