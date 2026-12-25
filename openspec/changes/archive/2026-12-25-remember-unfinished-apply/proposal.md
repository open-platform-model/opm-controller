## Why

The status knew only the last successful apply. After an apply that failed halfway, going back to the last good version changed nothing and the object showed `Ready=True`, while the cluster ran parts of the failed one. Objects that a failed apply had created were recorded nowhere, so a delete with prune left them behind.

## What Changes

- Before the first write of an apply the controller records it: `status.applyStartedAt`, and in `status.inventory` the union of the old inventory and what is about to be applied.
- While an apply is unfinished, no reconcile is a no-op.
- After a failure the inventory holds what can exist: objects that a read shows do not exist are removed.
- An inventory entry of an unfinished apply does not allow a write over an object that OPM does not manage.

SemVer: MINOR. One optional status field on two kinds.

## User stories

- As a user, I want a rollback to really roll back.
- As a user, I want a delete to remove what a failed install created.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `reconcile-loop-assembly`: the record of an apply, no-op detection and the inventory after a failure.
- `modulepackage-reconcile-loop`: the same for a ModulePackage.
- `ssa-apply`: what an entry of an unfinished apply proves.

## Impact

Both workload reconcilers, the apply guard, the two CRDs.
