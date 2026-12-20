# Proposal

## Why

After an edit of `spec.module.version`, a failed render leaves `ModuleResolved` as the last success wrote it. It stays `True` and names the version of the last success, not the version in the spec (open-platform-model/opm-controller#380). An operator who reads `kubectl` after a failed upgrade sees a version that the cluster does not run.

The render also fetches the module, so the controller cannot always tell a failed fetch from a failed render. The condition must not claim more than the controller knows.

The message also joins the module path, which already ends in its major, and the version with a second at sign: `opmodel.dev/modules/hello@v1@v1.0.6`.

## What Changes

- After every failed render, `ModuleResolved` is `Unknown`, with the same reason as `Ready` and a message that names the version in the spec. This holds for a render error, for a render timeout, and for a first reconcile that never had the condition.
- The message names the module in the CUE form, the full version in place of the major: `module resolved: opmodel.dev/modules/hello@v1.0.6`.
- The controller-conditions page describes the `Unknown` state and the new form.

SemVer: PATCH. Beta ships it as the next `-beta.N`.

## User stories

- As a platform operator, I want `ModuleResolved` to name the version in the spec after a failed upgrade, so that I do not read an old version as the running one.
- As a tool author, I want the reason of `ModuleResolved` to match `Ready`, so that one reason names one cause.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `status-conditions`: the status package sets `ModuleResolved=Unknown` and forms the module reference in the CUE form.
- `reconcile-loop-assembly`: a failed render sets `ModuleResolved=Unknown` with the reason of `Ready`.

## Impact

- Status: `internal/status/conditions.go`.
- Reconciler: `ReconcileModuleInstance` and `classifyRenderError` in `internal/reconcile/moduleinstance.go`.
- Docs: `docs/site/diagnostics/controller-conditions.md`.
- No API field, CRD or dependency changes.

## Enhancement

None.
