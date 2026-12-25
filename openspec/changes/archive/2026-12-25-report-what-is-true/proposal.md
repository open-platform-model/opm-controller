## Why

One slow render held every other object, because the number of renders was also the number of workers, and nothing said why. An instance that the controller may not read stayed `Ready=True` while nothing changed. A Platform that was deleted and created again passed for the old one and reported its new spec as built.

## What Changes

- The two controllers have more workers than there are render slots, and waiting for a slot is bounded. A waiting object says what it waits for.
- A confirmed Forbidden read of the own objects ends `Ready=True`.
- The platform package identity includes the UID of the Platform object.

SemVer: MINOR. One new condition reason.

## User stories

- As a user, I want my small app to deploy while a big one renders.
- As a user, I want Ready to mean that the controller can see my app.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `library-kernel-runtime`: workers, bounded waiting and the waiting report.
- `drift-detection`: a refused read ends `Ready`.
- `platform-module-generation`: the identity of a package.

## Impact

The render slot pool, both workload reconcilers, the Platform reconciler.
