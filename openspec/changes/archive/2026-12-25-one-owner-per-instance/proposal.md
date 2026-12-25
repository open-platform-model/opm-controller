## Why

The identity of an instance is made of module path, name and namespace. A ModuleInstance and a ModulePackage, or two packages, could apply one instance without a word. Deleting one removed the objects of both, the other stayed `Ready`, and a package never created them again.

## What Changes

- Before its first apply of an instance, an object looks for another owner of the identity. A second owner is refused with reason `DuplicateOwner`.
- Where two owners exist already, both go on, each says so, and neither prunes or deletes what the other lists.
- A ModulePackage creates the applied objects that are missing.

SemVer: MINOR. One new condition reason.

## User stories

- As a platform operator, I want a second install of one app refused, so that a delete cannot remove a running app.
- As a user of a package, I want a deleted object to come back.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `module-instance-ownership`: one owner for each instance identity.
- `modulepackage-reconcile-loop`: restore of missing objects.

## Impact

Both workload reconcilers, the apply guard result, the deletion cleanup.
