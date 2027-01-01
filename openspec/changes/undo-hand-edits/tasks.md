## 1. Put a changed value back

Seam: one ModuleInstance through its reconciler in a manager against a real API server; `apply.DetectDrift` and `apply.PutBack` against a real API server.
Evidence: none.

- [ ] 1.1 Add tests for the scenarios of the deltas
- [ ] 1.2 Add `driftCorrection` to `RolloutSpec` and generate CRDs, DeepCopy and the data of the controller module
- [ ] 1.3 Name field and program of a drifted object in `internal/apply` and in the `Drifted` message
- [ ] 1.4 Add `apply.PutBack` and let the preflight take from every program
- [ ] 1.5 Add the watches in `internal/livewatch`
- [ ] 1.6 Keep the last render and put back in `internal/reconcile`: on a wake, on the periodic reconcile and after a render with unchanged digests
- [ ] 1.7 Wire the watcher into the ModuleInstance controller and `cmd/main.go`
- [ ] 1.8 Record the decision that replaces ADR-012 and a part of ADR-019
- [ ] 1.9 Run `task dev:manifests dev:generate`, `task dev:fmt dev:vet dev:lint dev:test`, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
