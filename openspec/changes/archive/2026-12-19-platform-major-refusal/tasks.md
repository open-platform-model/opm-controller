# Tasks

## 1. Refuse a core major mismatch with its own reason

- [x] 1.1 API: name `CoreMajorMismatch` in the Ready reason list of the `conditions` doc comment in `api/v1alpha1/platform_types.go`, with what it means for a site reader; run `task dev:manifests dev:generate`
- [x] 1.2 Internal packages: add `CoreMajorMismatchReason = "CoreMajorMismatch"` beside `BuildFailedReason` in `internal/status/conditions.go`
- [x] 1.3 Controller: add envtest specs of the Platform failure path for the scenarios "A catalog on another core major is refused with its own reason", "A refusal of a platform that does not build keeps the reason", "The last good platform stays in use after a core major refusal" and "Another build failure keeps BuildFailed"
- [x] 1.4 Controller: add `platformBuildRefusal` and call it where `AcquirePlatformFromDir` fails in `internal/controller/platform_controller.go`
- [x] 1.5 Run `task controller-module:drift` and the gates `task dev:fmt dev:vet dev:lint dev:test`

## 2. Describe CoreMajorMismatch in the docs

- [x] 2.1 Change the install page test in `test/docs/install_page_test.go` for the scenarios "A catalog on another core major" and "A restart of the controller after a core major refusal"
- [x] 2.2 Rewrite the core major sentences of `docs/site/start/install-the-controller.md` (the Platform step and the move from the core 2 line) for `CoreMajorMismatch` and `PlatformNotReady`
- [x] 2.3 Add a `CoreMajorMismatch` row to `docs/site/diagnostics/controller-conditions.md`, and take the core major case out of the `BuildFailed` row
- [x] 2.4 Search all of `docs/` for other sentences that say a catalog on another core major gives `Generated`, `RenderFailed` or `BuildFailed`, and correct each
- [x] 2.5 Run `task docs:bundle:check` and the gates `task dev:fmt dev:vet dev:lint dev:test`
