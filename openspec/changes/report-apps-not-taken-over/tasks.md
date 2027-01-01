## 1. The report for an app that was not taken over

Seam: the instance loop against a real API server, with ServiceAccounts of few rights and an admission policy.
Evidence: none.

- [ ] 1.1 Add tests for the scenarios of `module-instance-ownership`
- [ ] 1.2 Let the guard say which objects name the cli and which the controller
- [ ] 1.3 Keep the refusal of drift detection, and compare such an app as a whole with `Report` and `Undo`
- [ ] 1.4 End the reconcile with `NotTakenOver` and its event
- [ ] 1.5 Update the page of the conditions, the page about ownership and `docs/RENDERING.md`
- [ ] 1.6 Run `task dev:fmt dev:vet dev:lint dev:test`, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
