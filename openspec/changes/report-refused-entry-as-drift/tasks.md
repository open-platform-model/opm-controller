## 1. Report the object as drifted

Seam: `apply.DetectDrift` against a real API server, and a reconcile of a ModuleInstance.
Evidence: none.

- [ ] 1.1 Add tests for the scenarios of the delta
- [ ] 1.2 Ask the library in `DetectDrift` when a diff fails, and count the object as drifted
- [ ] 1.3 Say it on the site page about conditions and in the upgrade notes
- [ ] 1.4 Run `task dev:fmt dev:vet dev:lint dev:test`, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
