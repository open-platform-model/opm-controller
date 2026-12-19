# Proposal

## Why

A Platform reported `Ready=True` with reason `Generated` when its catalog was built on another major of `opmodel.dev/core` than the controller. Each instance then failed with `RenderFailed`, and nothing on the Platform named the cause (open-platform-model/opm-controller#379).

Library `v1.0.0-beta.15`, now pinned on `main`, refuses such a platform when it is loaded, with `CoreMajorMismatchError`. The controller reports that refusal under `BuildFailed` today, beside unrelated build failures. An operator, the portal and an alert cannot tell this case from a missing pin.

This change gives the case a reason of its own, `CoreMajorMismatch`. The message names the catalog, its version and both core majors. The last good platform stays in use.

Part of https://github.com/open-platform-model/.github/issues/46

## What Changes

- The Platform reconciler reports `Ready=False` with reason `CoreMajorMismatch` when the kernel refuses the platform with `CoreMajorMismatchError`. The condition is `Stalled=True` and a Warning event carries the reason, as for every other Platform refusal.
- The message is the text of the library error, with no controller prefix.
- The store keeps the last good platform, so instances keep their renders.
- The reason list of the Platform API names `CoreMajorMismatch`. The CRD and the controller module data are regenerated.
- The install page and the controller-conditions page describe the new reason.

SemVer: PATCH. Beta ships it as the next `-beta.N`.

## User stories

- As a platform operator, I want the Platform to name a catalog on another core major, so that I fix the pin before any instance fails.
- As a portal user, I want a reason of its own for this case, so that the reason table tells it from a missing pin.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform-reconciler`: a core major mismatch sets `Ready=False` with reason `CoreMajorMismatch` and keeps the last good module.
- `platform-crd`: the Ready condition lists `CoreMajorMismatch`.
- `status-conditions`: the status package defines `CoreMajorMismatch`.
- `platform-module-generation`: a core major mismatch is no longer reported as `BuildFailed`.
- `docs-bundle`: the install page names `CoreMajorMismatch` for a catalog on another core major.

## Impact

- API: `api/v1alpha1/platform_types.go` doc comment, regenerated CRD in `config/crd/bases/` and `modules/opm_controller/zz_generated_crds.cue`.
- Reconciler: `PlatformReconciler` in `internal/controller/platform_controller.go`.
- Status: `internal/status/conditions.go`.
- Docs: `docs/site/start/install-the-controller.md`, `docs/site/diagnostics/controller-conditions.md`.
- Glossary: new term "Core major mismatch".
- No new dependency. The library pin moved before this change.

## Enhancement

None.
