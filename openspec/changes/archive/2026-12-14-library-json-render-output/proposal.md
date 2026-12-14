# Proposal

## Why

Library 1.0.0-beta.12 gives each rendered object to its caller as JSON bytes, not as a live CUE value. It removes the names that the controller calls to read a render: `object.Resource`, `object.Resources` and the step of an export error. The controller does not build on that release. The cascade bot moved the pin in open-platform-model/opm-controller#367, and the bot cannot change code, so that pull request cannot go green.

The controller must move before 1.0.0. After 1.0.0, library keeps this API for the whole major, and the cli pins the controller's install module, so the cli waits for this move too.

Tracker: open-platform-model/.github#38.

## What Changes

- The library pin in `go.mod` moves from `v1.0.0-beta.11` to `v1.0.0-beta.12`, with `task -x deps:cascade`.
- The render result of the controller (`internal/render`) holds the kernel's compiled objects as the kernel returned them. The adapter no longer converts them, and it still refuses a render whose objects share one apply identity.
- The conversion of a render for apply (`internal/reconcile`) gives the kernel's compiled objects to `object.Export`. Every error of the export is an apply failure named "converting resources", and the message names the component and the transformer that rendered the object. The branch for a failed CUE export goes, because the kernel exports to JSON when it renders: an output that will not export fails the render, with the reason `RenderFailed` as before.
- The install manifest renderer under `hack/controller-module/manifest` makes the same call.
- 24 test files build `kernel.Compiled` values with JSON in place of the removed resource type, and read an object through `object.Export` in place of `ToUnstructured`.
- The rendering note in `docs/` and the comments of the four production files say that a render result holds JSON and no CUE value.

What stays:

- The applied objects, the render digests, the inventory entries, the condition reasons, every flag and every CRD. The install manifest has the same bytes on both library releases.
- The window of the render slot. A reconcile holds its slot from the renderer call until the result is converted, and the conversion still drops the rendered objects from the result.
- `modules/opm_controller`. This change does not touch it.

SemVer: PATCH after GA. On the beta line the controller ships it as the next beta, 1.0.0-beta.12. The pull request title is `fix(deps): ...`, with no `!`. The image pull request of the install module follows the controller release, and the module then releases a patch, 0.2.1.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `kubernetes-tier-adoption`: the reconciler reads a render from the kernel's JSON with one `object.Export`; an output that will not export fails the render, and every failure of the export is an apply failure that names the component and the transformer.
- `kernel-module-renderer`: the renderer passes the kernel's compiled objects on unchanged, in place of a conversion to the library's resource type.
- `library-kernel-runtime`: the render slot and the drop after the export are stated for a result that holds JSON and no CUE value.
- `digest-computation`: the render digest is computed from the JSON that the kernel made; the words on dropped CUE values go.

## Impact

- API types: none. No CRD changes.
- Reconcilers: ModuleInstance and ModulePackage, in the Render phase only (the conversion of the render for apply). Apply, Prune and Status are not changed.
- Code: `go.mod`, `go.sum`, `internal/render/module.go`, `internal/render/kernel_module_renderer.go`, `internal/reconcile/converted.go`, comments in `internal/reconcile/moduleinstance.go` and `internal/reconcile/modulepackage.go`, `hack/controller-module/manifest/manifest.go`.
- Tests: 24 test files under `internal/controller`, `internal/reconcile`, `internal/render`, `test/integration/reconcile`, `test/integration/controllermodule` and `test/e2e`.
- Docs: `docs/RENDERING.md`.
- Other pull requests: the bot pull request open-platform-model/opm-controller#367 is not changed. The cascade closes it by itself after this change merges, because its branch then has no diff against `main`. Until then it stays red, and it needs no hold label, because nobody pushes to its branch.
- Release order: the change `crds-cite-no-enhancement` is in build at the same time, and the two share no file. Both land in the controller release 1.0.0-beta.12. When that change merges first, the release pull request of the controller shows a freshness warning for the library pin until this change merges.
- The cli follows with its own hand-made pull request after the controller release and the release of the install module.

## Enhancement

None.
