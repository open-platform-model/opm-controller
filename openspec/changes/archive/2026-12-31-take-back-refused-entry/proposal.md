## Why

After a port of an app was changed with `kubectl edit` or by `kubectl rollout undo`, the controller cannot change that port any more. The API server refuses each apply: `spec.template.spec.containers[0].ports[1].name: Duplicate value: "http"`. `kubectl` still owns the old list entry, so the apply cannot remove it, and two ports of one name are not allowed. No other new version of the app arrives either. With `spec.rollout.forceConflicts` the controller deletes the Deployment and creates it again for this refusal.

## What Changes

- When the API server refuses an object because of a list entry, or a field in one, that `kubectl` or the OPM CLI owns, the controller takes over exactly that, before it looks at `spec.rollout.forceConflicts`, and applies.
- One event with the reason `FieldsTakenBack` names each object, field and program.
- When another program owns the entry, the refusal stays and names that program and the field. With `spec.rollout.forceConflicts` the object is deleted and created again, as before.
- An apply that the API server accepts sends the same requests as before.

It holds for a ModuleInstance and a ModulePackage. Not covered: changes by hand that the API server does not refuse.

SemVer: PATCH. No field, condition reason, flag or right is new. One event reason is.

## User stories

- As an operator who changed a port with `kubectl` in an emergency, I want the next version to be applied, so that I can go on with the module and its values.
- As an operator, I want to see what an apply took back and from whom, so that I notice when a change by hand goes away.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ssa-apply`: a refusal that a takeover answers no longer stops the apply, and no longer deletes the object under force.
- `events-emission`: the event `FieldsTakenBack`.
- `reconcile-loop-assembly`: a takeover comes before the record of the apply.

## Impact

`internal/apply`, `internal/reconcile`, `internal/status`. The reconcilers of ModuleInstance and ModulePackage. The library moves to a version with `fieldowner.TakeOverRefused`.
