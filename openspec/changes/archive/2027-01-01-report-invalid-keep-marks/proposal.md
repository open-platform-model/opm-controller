## Why

The annotation `opmodel.dev/keep` allows only `true` and `false`. Any other value, such as `True` or the typing error `ture`, keeps the object, because an object that stayed by mistake can be deleted later and a deleted one does not come back. Nobody hears of the wrong value today. Somebody who meant `false` waits for a delete that never comes.

## What Changes

- One `Warning` event with the new reason `InvalidMark` names each object with such a value, the value, and the two allowed ones. It comes on the instance at an apply that writes, at a prune and at a delete.
- Nothing stops because of it: `Ready`, the outcome and the delete are as without the event.
- No event comes while an instance is at rest.
- The page about conditions lists the event, and the install page gets upgrade notes about the mark.

SemVer: MINOR. One event reason is added. No field, condition, right or flag is added. Affected: the reconcilers of `ModuleInstance` and `ModulePackage`.

## User stories

- As a user, I want to hear that the value of my mark is wrong, with the object and the value, so that I can correct it.
- As an operator, I want a wrong value never to stop an apply or a delete.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `events-emission`: the event, its text and its limits.
- `ssa-apply`: the plan of an apply names the marks with a value that is not allowed.
- `prune-stale-resources`: the result of a prune names those that held an object.

## Impact

The apply, the prune, the deletion cleanup, the events, the page about conditions and the page about installing the controller.
