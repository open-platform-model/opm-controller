## Why

Deleting a namespace that held instances with `spec.prune: true` left it `Terminating` for ever. Kubernetes removed the ServiceAccount and the RoleBinding first, and the controller then had no rights to prune, and none could be given back.

## What Changes

- When the instance's namespace is being deleted, the cleanup leaves every object of that namespace to Kubernetes and releases the finalizer.
- Objects outside the namespace are pruned as before. They hold the finalizer only when they cannot be removed, and the message names them and the ways out.
- A claim of the instance is deleted with the controller's own identity, also when other instances use it, and they are named in a warning event.
- The controller's role gains `get` on `namespaces` and `delete` on `transformerregistrations`. Without them it behaves as before.
- The `DeletionSAMissing` message no longer speaks of a release.

SemVer: MINOR. No API field changes. Two more RBAC verbs.

## User stories

- As a platform operator, I want a namespace delete to finish, so that I do not repair each instance by hand.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `finalizer-and-deletion`: a terminating namespace releases what lies inside it.
- `registration-removal-guard`: a terminating namespace removes the claim.

## Impact

Deletion cleanup of a ModuleInstance and a ModulePackage, the controller's ClusterRole in every form it ships in.
