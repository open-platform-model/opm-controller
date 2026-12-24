## Why

A provider module installs its software and a `TransformerRegistration` that names its catalog. Deleting the instance of such a provider removed the software at once, while other instances still used it. Only the registration was held, so the delete then hung, and the users stayed `Ready`.

## What Changes

- While other instances use its provider, the deletion of a ModuleInstance with `spec.prune: true` deletes nothing. It shows `Ready=False` with reason `DependentsRemain` and names them. It goes on by itself when the last one is gone.
- The annotation `opmodel.dev/force-provider-delete: "true"` deletes it anyway. The claim is released, and a warning event names the instances that lose their provider.
- The claim of a provider that is being deleted no longer counts that provider's own demand.

SemVer: MINOR. No field or flag changes. One new annotation.

## User stories

- As a platform operator, I want a delete of a provider that is in use to change nothing and to name the users, so that nothing stops working by surprise.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `registration-removal-guard`: deleting a provider instance in use removes nothing unless forced.

## Impact

Deletion cleanup of a ModuleInstance, its watches, the claim reconciler's dependent count. A ModulePackage cannot be the provider of a claim, so it is not affected.
