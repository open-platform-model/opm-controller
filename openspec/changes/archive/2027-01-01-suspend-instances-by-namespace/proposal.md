## Why

Somebody who repairs the storage of a namespace, and wants nothing to change meanwhile, sets `spec.suspend` on each instance in it. They have to remember which ones were suspended before, and an instance that arrives during the repair is installed in the middle of it.

## What Changes

- The annotation `opmodel.dev/suspend: "true"` on a Namespace suspends every ModuleInstance in it that this controller reconciles, also one that is created later. When the annotation goes away, the instances go on by themselves, except those with `spec.suspend` of their own.
- Only `"true"` and `"false"` are allowed. Any other value is reported as an error on each instance and suspends until it is corrected.
- `Ready=False/Suspended` and the `Suspended` event say what suspends. The event is sent once for each cause, no longer on every reconcile.
- A new Warning event, `InvalidNamespaceMark`, names a value that is not allowed.
- The controller's ClusterRole gets `list` and `watch` on namespaces, beside `get`. **A controller with the new image and the old role does not run**, so both have to be installed together, as `opm controller install` does.

Out of scope: ModulePackages, which a later change covers, and any annotation about deleting. An instance cannot take itself out of a suspended namespace.

SemVer: MINOR. Without the annotation an instance behaves as before, but for the repeated event.

## User stories

- As an administrator, I want to suspend all instances of a namespace with one annotation, so that nothing changes while I work on it.
- As an administrator, I want an instance that arrives meanwhile to wait, so that I do not have to watch for it.
- As a user, I want my instance to say why it is suspended, so that I know whom to ask.
- As an administrator, I want a typing error in the annotation to be reported, so that I can correct it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `suspend-resume`: an annotation on the namespace suspends its instances.
- `events-emission`: the `Suspended` event is sent once for each cause, and `InvalidNamespaceMark` is new.
- `finalizer-and-deletion`: the controller role may also list and watch namespaces.
- `platform-gated-rendering`: a Platform event enqueues no instance of a suspended namespace.

## Enhancement

None.

## Impact

- `internal/reconcile`, `internal/controller`, `internal/status`, `config/rbac` and the RBAC data of `modules/opm_controller`.
- The library version that reads the annotation has to be released first.
- The controller holds the metadata of all namespaces in memory.
