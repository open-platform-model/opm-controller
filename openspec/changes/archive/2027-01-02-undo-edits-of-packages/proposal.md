## Why

An app that comes from Git through a ModulePackage has the same hand edits as a ModuleInstance, and nothing even reports them: a package is not compared with the cluster at all. Its field `spec.rollout.driftCorrection` exists and does nothing.

## What Changes

For a ModulePackage with `spec.rollout.driftCorrection: Report` or `Undo`:

- Everything that the setting does for a ModuleInstance holds for the package too: additions, ports, disks, deleted objects, the pauses and the end of a fight, `InSync`, `WatchForbidden`, and the fields that an object names to be left alone.
- The package gets the condition `Drifted` and the events `DriftUndone` and `DriftUndoGivenUp`.
- The whole app is compared every `spec.interval`, which a package has already.

Without the setting a package has no `Drifted`, no watch and no comparison, as before.

SemVer: MINOR. A field that did nothing now does what it says.

## User stories

- As an operator who installs from Git, I want a forgotten hand edit to go back, so that the cluster is what Git says.
- As a module author, I want the setting to mean the same wherever my module is installed.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `drift-correction`: packages.
- `drift-detection`: a package is compared with the setting.
- `render-input-key`: a package with the setting compares in a skipped reconcile.
- `modulepackage-reconcile-loop`: a reconcile with unchanged digests can write an object that exists.

## Impact

`internal/reconcile` (undo and the package loop), `internal/controller` (the package controller opens watches), `cmd/main.go`, the texts of `api/v1alpha1` and the CRDs.
