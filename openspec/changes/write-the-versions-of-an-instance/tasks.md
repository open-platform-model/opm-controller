# Tasks

## 1. The list of an instance of the controller

Seam: `ReconcileModuleInstance` against the API server of envtest, with a renderer of the test.
Evidence: the tests of the scenarios, and the controller in a kind cluster.

- [ ] 1.1 Add tests for the scenarios of the delta
- [ ] 1.2 The annotation in `api/v1alpha1`
- [ ] 1.3 `internal/reconcile`: work out the list and write it, after an apply, after a reconcile without a change, and when a render is skipped
- [ ] 1.4 Run `task dev:test`, `task check:commit`, `task cite-lint`, `task controller-module:drift` and `task docs:bundle:check`
