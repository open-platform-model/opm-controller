## Why

Whoever wants to turn `driftCorrection: Undo` on for an app that is running cannot see first what would go. Nobody can tell either whether an app without a `Drifted` condition is in order or was not looked at, and an account that may not watch its objects loses the quick undo without a word. How often the controller looks at a whole app is one setting for all apps.

## What Changes

For a ModuleInstance:

- `spec.rollout.driftCorrection` gets the value `Report`. The controller then finds the same edits as with `Undo`, within seconds, names them in `Drifted` with field and program, and writes nothing.
- With `Report` or `Undo`, `Drifted` is always there. It is `False` with reason `InSync` when nothing differs.
- When the account of the app may not list or watch its objects, `Drifted` is `False` with reason `WatchForbidden` and names the missing rights. Edits are then found when the whole app is looked at.
- `spec.interval` says how often the controller looks at the whole app. Without it the flag `--instance-reconcile-interval` counts, as before.
- An app whose rollout is stuck is looked at on that interval too, and not only after 30 minutes.

Not covered: a ModulePackage, and fields that an object names as not managed by OPM.

SemVer: MINOR. One optional field and one new value of an enum.

## User stories

- As an operator, I want to see what was changed by hand before I let the controller undo it.
- As an operator, I want to know that an app is as its module describes it, and since when that was checked at the latest.
- As the owner of a namespace, I want to be told which right my ServiceAccount lacks.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `drift-correction`: `Report`, `InSync`, `WatchForbidden`.
- `drift-detection`: what a comparison without a render does.
- `reconcile-loop-assembly`: the interval of one instance.
- `instance-health`: a stuck rollout and the interval.

## Impact

`api/v1alpha1`, the CRD and the controller module, `internal/reconcile`, `internal/livewatch`, `internal/status` (two reasons).
