## Why

When an app is deleted, or a new version no longer has an object, the controller deletes everything that is the instance's own. A user has no way to say "this one object stays", for example an object that a database operator turns into a database: with the object go its disks. The library now reads the annotation `opmodel.dev/keep` in the rule that both OPM programs ask before a delete. With it alone the controller would keep a marked object, but report it as a problem.

## What Changes

- The controller takes the library that knows the mark. A prune and the delete of an app leave a marked object in place, also a PersistentVolumeClaim under `spec.dataPolicy: Delete`.
- The event `LeftBehind` is `Normal` when only marked objects, Namespaces and CustomResourceDefinitions were left.
- A marked claim is named by `LeftBehind` and not by `ClaimsKept`, also when it carries the earlier identity of its app.
- The descriptions of `spec.prune` and `spec.dataPolicy` name the mark. Only their text changes.

Not in this change: the forced recreate of `spec.rollout.forceConflicts`, and the report of a mark with a value that is not allowed.

SemVer: MINOR. No field, condition, right or flag is added. Without a mark nothing changes. Affected: `ModuleInstance`, `ModulePackage` and their reconcilers.

## User stories

- As a user, I want to mark one object so that it stays when its app is deleted.
- As a user, I want a mark that I set by hand to survive everything the controller applies.
- As an operator, I want no warning for an object that stayed on purpose.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `prune-stale-resources`: a marked object is not deleted, and the field descriptions say so.
- `events-emission`: the type of `LeftBehind`.
- `ssa-apply`: an apply leaves a mark alone that a user set, and a marked finished task still runs anew.

## Impact

The prune, the deletion cleanup, the CRDs, the generated CRD data of the controller module, and the page about deletion and pruning. Needs the library release that holds the keep annotation.
