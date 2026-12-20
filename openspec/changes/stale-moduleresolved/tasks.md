# Tasks

## 1. ModuleResolved is Unknown after a failed render

- [ ] 1.1 Internal packages: add unit tests in `internal/status/conditions_test.go` for the scenarios "A path that ends in its major", "A path with no major" and "Unknown after True"
- [ ] 1.2 Internal packages: add `ModuleRef` and `MarkModuleUnresolved` in `internal/status/conditions.go`
- [ ] 1.3 Controller: add envtest specs in `internal/controller` for the scenarios "A failed render after an upgrade", "A failed first render", "A render timeout" and "A render that succeeds", and change the integration test in `test/integration/reconcile/reconcile_test.go` that asserts no `ModuleResolved` after a failed render
- [ ] 1.4 Controller: call `MarkModuleUnresolved` in each branch of `classifyRenderError` and in the render timeout branch, and form the reference with `ModuleRef` where `MarkModuleResolved` is called, in `internal/reconcile/moduleinstance.go`
- [ ] 1.5 Run the gates `task dev:fmt dev:vet dev:lint dev:test`

## 2. Describe ModuleResolved in the docs

- [ ] 2.1 Rewrite the `ModuleResolved` row of `docs/site/diagnostics/controller-conditions.md` for the CUE form, and add a row for `Unknown` after a failed render
- [ ] 2.2 Search all of `docs/` for other sentences that say `ModuleResolved` stays `True` after a failure or show the old form, and correct each
- [ ] 2.3 Run `task docs:bundle:check` and the gates `task dev:fmt dev:vet dev:lint dev:test`
