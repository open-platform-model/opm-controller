## 1. Report, and a condition that always answers

Seam: one ModuleInstance through its reconciler in a manager against a real API server; the CRD; `instanceRequeue`.
Evidence: none.

- [x] 1.1 Add tests for the scenarios of the deltas
- [x] 1.2 Add `Report` and `spec.interval` to the API, the CRD and the controller module
- [x] 1.3 Compare and report without a write, and remember what differs
- [x] 1.4 Set `InSync`, and `WatchForbidden` from what the watches are told
- [x] 1.5 Take the interval of the instance, also for a stuck rollout
- [x] 1.6 Update `docs/RENDERING.md`, ADR-023 and the page of the conditions
- [x] 1.7 Run `task dev:fmt dev:vet dev:lint dev:test`, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
