## Why

When somebody changes a port of an app with `kubectl`, drift detection fails for the whole ModuleInstance: the API server refuses its dry run of that object. `Drifted` then says nothing about the change, nor about any other object, and a deleted object of the same app does not come back.

## What Changes

- An object whose dry run is refused because another program holds a list entry that the render does not have counts as drifted, whoever that program is.
- Drift detection goes on with the other objects, and missing ones are restored.

It holds for a ModuleInstance. A ModulePackage has no drift detection.

SemVer: PATCH. No condition, reason or field is new.

## User stories

- As an operator, I want `Drifted` to name the object whose port was changed by hand, so that I learn of it before the next version.
- As an operator, I want a deleted object to come back, also when a port of another one was changed by hand.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `drift-detection`: such a refusal is drift and no failure.
- `failure-counters`: it does not count.

## Impact

`internal/apply`, the function `DetectDrift`. The reconciler of ModuleInstance.
