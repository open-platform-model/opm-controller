## Why

A new version that makes the disk of a StatefulSet in another way started the app on a new, empty disk. With `spec.rollout.forceConflicts` the controller deleted and created the StatefulSet by itself, the app was Ready, and with `spec.dataPolicy: Delete` the old disk was deleted.

## What Changes

- An apply that would make a StatefulSet use another claim than the one that holds its data is refused before the first write, with reason `DiskRefused`.
- A claim that lost its instance label is never deleted by the controller.
- The role of the controller may `get` and `list` PersistentVolumeClaims.

SemVer: MINOR. One new condition reason.

## User stories

- As a user, I want an update never to start my database on an empty disk.
- As a user, I want to keep a claim by taking its label.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ssa-apply`: the disks are checked before the first write.
- `prune-stale-resources`: a released claim is not deleted.

## Impact

The apply of ModuleInstance and ModulePackage, the prune, the deletion cleanup, the forced recreate and the RBAC of the controller. Needs library 1.5.0.
