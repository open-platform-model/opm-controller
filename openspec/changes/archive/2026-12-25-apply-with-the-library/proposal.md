## Why

A server-side apply leaves things behind or undone: a key removed from a Secret written with `stringData` stays, a dropped replica count falls to one, a changed Job cannot be updated, and a refused object left half a render applied.

## What Changes

- Every object is sent as a dry run before the first write, and one refusal writes nothing.
- The keys and the replica count that the apply cannot handle are handled before it, with the library's verdicts.
- A finished Job whose task changed is replaced, by the record in `status.tasks`.
- The apply takes over the fields the cli applied.

SemVer: MINOR. Two new event reasons.

## User stories

- As a user, I want a removed password to be gone.
- As a user, I want a changed migration to run once.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ssa-apply`: what happens before and beside the staged apply.

## Impact

Both workload reconcilers, the apply package, the library pin.
