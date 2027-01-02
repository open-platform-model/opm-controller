## 1. The report for an app that was not taken over

Seam: the instance loop against a real API server, with ServiceAccounts of few rights and an admission policy.
Evidence: `internal/controller/not_taken_over_test.go`, `test/integration/reconcile/not_taken_over_test.go`, and a trial in a kind cluster with an app that controller 1.6.1 had called Ready.

- [x] 1.1 Add tests for the scenarios of `module-instance-ownership`
- [x] 1.2 Let the guard say which objects name the cli and which the controller
- [x] 1.3 Keep the refusal of drift detection, and compare such an app as a whole with `Report` and `Undo`
- [x] 1.4 End the reconcile with `NotTakenOver` and its event
- [x] 1.5 Update the page of the conditions, the page about ownership and `docs/RENDERING.md`
- [x] 1.6 Leave the label of the cli out of `Drifted` while the app is not taken over
- [x] 1.7 Run `task dev:fmt dev:vet dev:lint dev:test`, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
