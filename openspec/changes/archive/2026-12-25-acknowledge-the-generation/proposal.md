## Why

A client that takes an instance over must know that no apply of the controller is under way before it reads the inventory. The acknowledgement already tells that, and no spec promised it.

## What Changes

The spec states the promise, and a test holds it. No behaviour changes.

SemVer: PATCH.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `module-instance-ownership`: what the acknowledgement promises.

## Impact

None.
