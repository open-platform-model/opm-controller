## Why

With `spec.rollout.forceConflicts: true` the controller deletes and creates again an object whose update the API server refuses. This delete does not ask the library's delete verdict, so it also removes an object that a user or a module marked with `opmodel.dev/keep`. A marked database would come back empty.

## What Changes

- The apply does not delete and create again a marked object. The mark counts on the object in the cluster and on the rendered one, also when only one of them has it: the version that brings the mark must not be the one that deletes the object.
- Such an apply is refused before the first write. `Ready` is `False` with the reason `ApplyFailed`, as for every refused object, and the message names the object and the mark.
- The client that sends the deletes of an apply refuses such a delete too. That covers an object that could not be judged before the first write, and a mark that was set after it.
- The description of `spec.rollout.forceConflicts` names the mark.

SemVer: MINOR. No field, condition reason, right or flag is added. Without a mark nothing changes. Affected: `ModuleInstance`, `ModulePackage` and their reconcilers.

## User stories

- As a user, I want `forceConflicts` never to delete an object that I marked to stay.
- As a user, I want to read which object holds a new version back, and why.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ssa-apply`: a forced recreate leaves a marked object in place.
- `status-conditions`, `events-emission`: `ClaimConflict` is about a claim without a mark. A marked one is `ApplyFailed`.
- `modulepackage-reconcile-loop`, `prune-stale-resources`: the forced recreate of a claim under `spec.dataPolicy: Delete` has the same exception.

## Impact

The apply, the CRDs, the generated CRD data of the controller module, and the pages about ownership on apply and about deletion and pruning.
