## Why

With `driftCorrection: Undo`, a program that sets its own value again after each undo makes the controller answer each time, within a second and without an end. Each round can replace the pods of the app twice, so it costs far more than the requests. Nobody is told that two programs want the same field.

## What Changes

With `Undo` on a ModuleInstance:

- The first undo of an object comes at once. When the value is changed again, the next one waits 10 seconds, then twice as long each time, up to one hour.
- After 20 undos the controller gives in for that object. `Drifted` is `True` with the new reason `DriftUndoGivenUp`, and one Warning event names the object, the field, the program and the number of tries. The other objects are looked after as before.
- It begins anew with a new version, when somebody sets `opmodel.dev/reconcile-requested-at`, and when the value has held for one hour.
- An object that is deleted again and again is counted in the same way.
- An object that cannot be compared or written is tried again after growing pauses too, up to 5 minutes, and without an end.
- Two new flags of the controller: `--drift-max-tries` (default 20) and `--drift-max-pause` (default 1h).

Not covered: a ModulePackage.

SemVer: MINOR. No API changes.

The pauses need a memory of earlier undos. It stays in the process. A count in the status would cost a write for each try and would only matter after a restart, where a new beginning costs little.

## User stories

- As an operator, I want to hear which program wants another value than my module, so that I can decide who owns the field.
- As an administrator of a cluster with hundreds of apps, I want a fight to become cheap by itself, and to set how long it goes on.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `drift-correction`: pauses, giving in, a new beginning, and the two flags.

## Impact

`internal/reconcile`, `internal/livewatch`, `internal/status` (one reason), `cmd` (two flags). The reconciler of ModuleInstance.
