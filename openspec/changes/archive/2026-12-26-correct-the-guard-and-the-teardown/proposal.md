## Why

A review of the disk guard and of the teardown found four faults. A deleted StatefulSet was not restored beside a leftover claim. A recorded wait in a terminating namespace was not released when the ServiceAccount went. A claim that lost both instance labels was deleted. A module path that the CLI had changed could be advised as the one to restore.

## What Changes

- A restore of the render applied last goes on when the claim it mounts exists.
- A recorded wait is released without a read, also in a terminating namespace.
- A listed claim without the instance name label is never deleted.
- The module path is dropped when the last apply was not the controller's.
- The role of the controller holds no right on claims.

SemVer: MINOR, part of the same release as the guard.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ssa-apply`: a restore.
- `prune-stale-resources`: which claim is released.
- `condition-messages`: when the module path is named.
- `finalizer-and-deletion`: what a try as a gone ServiceAccount leaves.

## Impact

The apply, the deletion cleanup and the status of ModuleInstance and ModulePackage, the RBAC of the controller.
