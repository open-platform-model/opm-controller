## 1. Leave named fields alone

Seam: one ModuleInstance and one ModulePackage through their reconcilers against a real API server; `apply` against a real API server.
Evidence: none.

- [x] 1.1 Add tests for the scenarios of the deltas
- [x] 1.2 Take the version of the library that has `KeepUnmanaged`
- [x] 1.3 Ask it at each read: disk guard, preflight, take-over, comparison, additions
- [x] 1.4 Apply with the version that was read, and read again after a conflict
- [x] 1.5 Report what was left alone and what was not found
- [x] 1.6 Name the invalid field of a refused undo, and count no conflict
- [x] 1.7 Update `docs/RENDERING.md`, ADR-023 and the page of the conditions
- [x] 1.8 Run `task dev:fmt dev:vet dev:lint dev:test`, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
