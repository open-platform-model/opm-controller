## Why

The longest errors wrote no event, the metrics of a deleted instance stayed until a restart, a folder whose name holds two dots was refused as a path, and an instance that was applied without a provider still blocked the delete of that provider.

## What Changes

- Every event note is cut to the length the API server accepts.
- The metrics of an instance that is gone are dropped.
- `spec.path` is judged by its elements, not by the text `..`.
- A contract that the CLI skipped makes a CLI-managed instance no user of the provider.

SemVer: PATCH.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `events-emission`: the length of a note.
- `metrics`: the series of a deleted instance.
- `modulepackage-artifact-loading`: how `spec.path` resolves.
- `registration-removal-guard`: a skipped contract is no demand.

## Impact

The event recorder, the metrics, the path navigation and the counts of the users of a provider.
