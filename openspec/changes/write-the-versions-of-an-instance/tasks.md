# Tasks

## 1. The list of an instance of the controller

Seam: `ReconcileModuleInstance` against the API server of envtest, with a renderer of the test.
Evidence: the tests of the scenarios, and the controller in a kind cluster.

- [x] 1.1 Add tests for the scenarios of the delta
- [x] 1.2 The annotation in `api/v1alpha1`
- [x] 1.3 `internal/reconcile`: work out the list and write it at the end of every reconcile
- [ ] 1.4 Run `task dev:test`, `task check:commit`, `task cite-lint`, `task controller-module:drift` and `task docs:bundle:check`
