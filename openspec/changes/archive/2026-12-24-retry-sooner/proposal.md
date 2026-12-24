## Why

Four things left a user waiting or misinformed. After a restart, an instance with earlier failures waited up to five minutes for a platform that was ready. After missing rights were given back, an instance stayed failed for up to 30 minutes and nothing could start a retry. An instance whose ServiceAccount did not exist showed `Ready=True`. With prune off, objects that left the render were forgotten without a word.

## What Changes

- Instances and packages that wait on `PlatformNotReady` are reconciled when the platform package is first built.
- The annotation `opmodel.dev/reconcile-requested-at` starts a reconcile at once. `status.lastHandledReconcileAt` records the value acted on.
- A ModuleInstance or ModulePackage whose ServiceAccount does not exist is `Ready=False` with reason `ImpersonationFailed`, also when nothing has changed. A read that fails for another cause changes nothing.
- With prune off, one `LeftBehind` event names the objects that left the render.

SemVer: MINOR. One new annotation and one optional status field.

## User stories

- As a platform operator, I want to start a retry after I repaired the cause, so that I do not wait for the recheck.

## Enhancement

None.

## Capabilities

### New Capabilities

- `reconcile-requests`: a reconcile on request.

### Modified Capabilities

- `drift-detection`: a ServiceAccount that does not exist ends `Ready`.
- `serviceaccount-impersonation`: the same, on every path.
- `instance-health`: `Healthy` is read then too.
- `platform-gated-rendering`: the first build wakes who waits.
- `prune-stale-resources`: unpruned objects are named.

## Impact

Both workload reconcilers, the Platform and TransformerRegistration watches, the platform store, the two CRDs.
