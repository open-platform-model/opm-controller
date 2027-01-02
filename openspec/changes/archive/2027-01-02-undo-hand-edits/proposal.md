## Why

A value that somebody changes by hand on an object of an app stays changed. The controller compares the cluster with the render after 30 to 40 minutes, reports `Drifted` and the object, and puts nothing back until the app itself changes. Who scaled an app down at night and forgot it finds out on the next busy day.

## What Changes

- A new optional field `spec.rollout.driftCorrection` with the values `None` (default) and `Undo`.
- With `Undo` on a ModuleInstance, a value that the module sets goes back within seconds, whichever program changed it. One event with the reason `DriftUndone` names the object, the field and the program.
- The `Drifted` message names the field and the program too, with every setting.
- For an instance with `Undo` the controller watches the objects of the app, as the identity that applies them, and keeps the last render in memory, so that an edit costs no render.

Without the field nothing is undone and nothing is watched. Not covered yet: what was added by hand, a value that another program sets again and again, and a ModulePackage.

SemVer: MINOR. One API field and one event reason are new.

The watch and the render in memory are new parts that run all the time. They are there because "within seconds" needs the first and a render for each edit would take seconds and a render slot. They exist only for an instance with `Undo`.

## User stories

- As an operator, I want a forgotten edit by hand to go back by itself, so that an app stays what its description says.
- As an operator, I want to read which field of which object went back and who had changed it, so that I find the person or the program.
- As an operator who edits by hand on purpose, I want nothing to change unless I ask for it.

## Enhancement

None.

## Capabilities

### New Capabilities

- `drift-correction`: when and how a changed value is put back.

### Modified Capabilities

- `drift-detection`: detection no longer always stops at the report, and the message names field and program.
- `render-input-key`: a reconcile of an instance with `Undo` compares although it does not render.
- `events-emission`: the event `DriftUndone`.

## Impact

`api/v1alpha1` (`RolloutSpec`) and the CRDs of ModuleInstance and ModulePackage, `internal/apply`, `internal/reconcile`, `internal/controller`, `internal/status`, a new package for the watches, `cmd/main.go`. The reconciler of ModuleInstance. A new decision record replaces ADR-012 and the part of ADR-019 that refuses a watch on applied objects.
