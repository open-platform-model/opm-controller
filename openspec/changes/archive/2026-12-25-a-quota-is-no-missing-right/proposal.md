## Why

A full quota was reported as `ImpersonationFailed`, a missing right, and tried again after 30 minutes. Raising the quota did not help until then.

## What Changes

A Forbidden answer that a quota, a LimitRange, PodSecurity or an admission webhook gives is a failed apply or prune, retried on the backoff.

SemVer: PATCH.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `serviceaccount-impersonation`: which refusals stall.

## Impact

The ModuleInstance apply and prune.
