## 1. Additions and exceptions

Seam: one ModuleInstance through its reconciler in a manager against a real API server; `apply.DetectEdits` and `apply.PutBack` against a real API server.
Evidence: none.

- [ ] 1.1 Add tests for the scenarios of the deltas
- [ ] 1.2 Find additions in the managed fields and name them, with the exceptions
- [ ] 1.3 Take them over and remove them in `apply.PutBack`, after a dry run
- [ ] 1.4 Find what the controller holds and the render does not have
- [ ] 1.5 Keep the size of a grown claim, in the comparison and in the undo
- [ ] 1.6 Go on after an object that cannot be compared
- [ ] 1.7 Leave a deleted Job that had finished, and drop it from the inventory
- [ ] 1.8 Update `docs/RENDERING.md`
- [ ] 1.9 Run `task dev:fmt dev:vet dev:lint dev:test`, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
