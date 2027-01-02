## Why

Three gaps keep somebody from waiting until an app works. A Job that ended in failure reads as "not ready yet", so a wait runs until its time is over. `Healthy` can come up to two minutes late, and never soon after an undo or a request. And a package that needs a database can only wait until the database is installed, not until it works.

## What Changes

- `Healthy` is `False` with the new reason `JobFailed` when a Job of the app ended in failure. It was `NotRolledOut`.
- In the 10 minutes after an apply, after an undo and after a request with `opmodel.dev/reconcile-requested-at`, `Healthy` is at most 15 seconds late. That holds for an app that is stuck too.
- `spec.dependsOn[].waitFor` of a ModulePackage: `Ready` (default, as before) or `Healthy`. With `Healthy` the package is installed only when the other one is healthy. Later a new version of it waits while the other one is not healthy, with `Reconciling=True` and the new reason `DependencyNotHealthy`. `Ready` keeps its value, and hand edits are still undone.

SemVer: MINOR. New optional field, two new reasons.

## User stories

- As an operator, I want a wait to end at once when a migration has failed, and to hear which one.
- As an operator, I want the shop to start when its database works, and not to be touched by a crash of the database weeks later.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `instance-health`: the reason `JobFailed`, and the faster look.
- `modulepackage-depends-on`: `waitFor`.
- `drift-correction`: edits of a package whose new version waits.

## Impact

`api/v1alpha1` (`DependencyReference` takes the place of the Flux type, the stored objects stay the same) and the CRD, `internal/reconcile` (health, the package loop, undo), `internal/controller` (a package that turns healthy wakes those that wait for it).
