## Why

With `driftCorrection: Undo` a changed value goes back, but what somebody adds by hand stays: a label, a variable, a whole container. So the app is still not what its description says. Some edits need the opposite care: a restart is no change of the app, a disk that was made larger cannot be made smaller, and a finished Job must not run again.

## What Changes

With `Undo` on a ModuleInstance:

- What was added with `kubectl` and the module does not set is removed within seconds. What another program added stays.
- `kubectl rollout restart` is neither undone nor reported.
- An annotation that begins with `opmodel.dev/` and that the module does not set stays and is not reported.
- A port that was changed by any program goes back.
- A deleted object comes back within seconds. A Job that had finished does not.

With every setting:

- The size of a PersistentVolumeClaim that is larger than the module says is no drift, and is never made smaller.
- One object that cannot be compared does not end the comparison of the others.

Not covered: a program that sets its value again and again, and a ModulePackage.

SemVer: MINOR. No API changes.

Removing an addition needs the controller to take over its ownership first, which is one more kind of write. Server-side apply removes only what its own manager holds, so there is no simpler way that leaves the additions of other programs alone.

## User stories

- As an operator, I want a container or a variable that somebody added by hand to go away, so that the app is what its description says.
- As an operator, I want to restart an app with `kubectl rollout restart` and not have it restarted a second time.
- As an operator, I want a disk that I made larger to stay so, without an error in the report.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `drift-correction`: additions, the exceptions, deleted objects.
- `drift-detection`: a grown claim is no drift, and one failure does not hide the other objects.

## Impact

`internal/apply` (comparison, takeover, apply of one object) and `internal/reconcile`. The reconciler of ModuleInstance.
