## Why

A package that waited for another package or for a Flux source started late: only after its full interval, often 5 minutes or an hour. A package with a source in another namespace never heard of a new revision before that.

## What Changes

- A package that turns Ready wakes the packages that list it in `spec.dependsOn`.
- A source that turns Ready, or gets a new artifact, wakes the packages that name it, in every namespace.
- A source that is not ready and a download that failed are retried on a short delay that grows up to `spec.interval`.

SemVer: MINOR.

## User stories

- As a user, I want a package to start when what it waits for is there.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `modulepackage-depends-on`: a ready dependency wakes its dependents.
- `source-resolution`: what of a source wakes a package, and when a failed source is retried.

## Impact

The ModulePackage controller and its reconcile loop. The text of `spec.interval`.
