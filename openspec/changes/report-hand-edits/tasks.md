## 1. Report, and a condition that always answers

Seam: one ModuleInstance through its reconciler in a manager against a real API server; the CRD; `instanceRequeue`.
Evidence: none.

- [ ] 1.1 Add tests for the scenarios of the deltas
- [ ] 1.2 Add `Report` and `spec.interval` to the API, the CRD and the controller module
- [ ] 1.3 Compare and report without a write, and remember what differs
- [ ] 1.4 Set `InSync`, and `WatchForbidden` from what the watches are told
- [ ] 1.5 Take the interval of the instance, also for a stuck rollout
- [ ] 1.6 Update `docs/RENDERING.md`, ADR-023 and the page of the conditions
- [ ] 1.7 Run `task dev:fmt dev:vet dev:lint dev:test`, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
