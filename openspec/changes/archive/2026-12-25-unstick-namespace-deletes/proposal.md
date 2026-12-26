## Why

The delete of a namespace could still hang. A deletion that stalled a moment before the namespace delete was looked at again only after 30 minutes. An instance that owns an object outside its namespace hung for good, because its ServiceAccount goes with the namespace, also when the rights of that ServiceAccount still stand.

## What Changes

- A stalled deletion is looked at again after one minute.
- In a terminating namespace, the objects outside it are removed under the name of the ServiceAccount also when the ServiceAccount is gone. RBAC decides. After a refusal the deletion holds as before.

SemVer: MINOR.

## User stories

- As a user, I want `kubectl delete namespace` to finish.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `finalizer-and-deletion`: the recheck of a stalled deletion and the identity of a teardown.

## Impact

The deletion cleanup of ModuleInstance and ModulePackage.
