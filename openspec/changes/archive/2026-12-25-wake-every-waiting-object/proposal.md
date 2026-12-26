## Why

An instance or package that was marked `PlatformNotReady` in the same instant in which the platform was built was not woken. The list of marked objects was read before the mark was written or reached the cache, so the object waited for its backoff, up to 5 minutes.

## What Changes

The controller keeps, in the process, the objects whose render found no platform, and wakes them when the store is filled.

SemVer: PATCH.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform-gated-rendering`: every object that found no platform is woken by the build.

## Impact

The two workload reconcilers and the source that wakes them.
