## Why

Whether the controller deletes the objects of an app stands on each app only, as `spec.prune`. Nobody can protect a whole namespace from deletions, and nobody can change what an app without `spec.prune` does: its objects always stay.

## What Changes

- The annotation `opmodel.dev/prune` on a Namespace decides together with `spec.prune` whether the controller deletes objects of the apps in it, for ModuleInstances and ModulePackages. `"false"` protects them, also those with `spec.prune: true`. `"true"` lets those be deleted that say nothing themselves.
- A new launch parameter, `--default-prune`, says what counts when neither the app nor the namespace says something. It is `false` by default, which is what the controller does today.
- A "no" wins, wherever it is set. A value of the annotation other than `"true"` and `"false"` is an error that is reported on each app and counts as "no".
- `status.prune` reports the value that counts and what decided it.
- `spec.prune: false` and an app without `spec.prune` are no longer the same: the first is a "no", the second leaves the decision to the namespace and the parameter.
- The `LeftBehind` event for objects that left the render names the setting that kept them.

Out of scope: what never is deleted today (Namespaces, CustomResourceDefinitions, and PersistentVolumeClaims without `spec.dataPolicy: Delete`) stays as it is.

SemVer: MINOR. Without the annotation and the parameter nothing is deleted that was kept before, and the other way round. The Go type of `spec.prune` changes from `bool` to a pointer; the stored objects do not.

**Update the cli first.** The cli 1.7.0 reads `spec.prune` only. Where the annotation or the parameter says yes, its `opm instance delete` announces that the objects stay, and the controller deletes them.

## User stories

- As an administrator, I want to protect a namespace from deletions with one annotation, so that a deleted record does not take a running app with it.
- As an administrator of a cluster for trials, I want deleted apps to be gone without a setting on each of them.
- As a user, I want to see on my app what happens to its objects when I delete it, and why.

## Capabilities

### New Capabilities

- `prune-decision`: what decides whether the controller deletes, how it reads it, and how it reports it.

### Modified Capabilities

- `prune-stale-resources`, `finalizer-and-deletion`, `modulepackage-reconcile-loop`, `module-instance-ownership`: they ask the value that counts instead of `spec.prune`.
- `suspend-resume`: a change of the new annotation wakes the instances of a namespace too.
- `reconcile-loop-assembly`, `render-input-key`: a reconcile that skips its render writes a changed `status.prune` too.
- `events-emission`: `InvalidNamespaceMark` is sent for the new annotation too.

## Enhancement

None.

## Impact

- `api/v1alpha1` and the CRDs, `cmd`, `internal/reconcile`, `internal/controller`, `internal/status`, and the CRD data of `modules/opm_controller`. No new right. The controller module passes the parameter through `#config.extraArgs`.
