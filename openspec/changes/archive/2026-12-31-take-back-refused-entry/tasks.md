## 1. Take over the entry in the way

Seam: `apply.Preflight` with `Plan.TakeBack` against a real API server, and one reconcile of each kind.
Evidence: none.

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 Ask the library for every refused dry run in `internal/apply`, before force and before the exceptions, and name another program in the refusal
- [x] 1.3 Add `Plan.Settled` and `Plan.TakeBack`: patch, ask again, three times at most
- [x] 1.4 Call them in `internal/reconcile` between the checks and the record, and write the event
- [x] 1.5 Say it on the site pages about ownership and conditions, and in the upgrade notes
- [x] 1.6 Run `task dev:fmt dev:vet dev:lint dev:test`, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
