## Why

The annotation `opmodel.dev/suspend` on a Namespace suspends the ModuleInstances in it. The ModulePackages in the same namespace still go on, so a change in Git reaches the cluster while an administrator believes that nothing changes.

## What Changes

- The annotation suspends the ModulePackages of the namespace too, with the same values, messages and events as for a ModuleInstance.
- The namespace that counts is the one the ModulePackage is in. A package in another namespace that installs objects into the suspended one is not suspended.
- For a ModulePackage the `Suspended` event is sent once for each cause, no longer on every reconcile.

SemVer: MINOR. Without the annotation a package behaves as before, but for the repeated event.

## User stories

- As an administrator, I want one annotation to hold everything OPM runs from a namespace, however it was installed.
- As a user of Git, I want my package to say why a commit does not arrive.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `modulepackage-reconcile-loop`: an annotation on the namespace suspends a package.
- `events-emission`: the two events of a suspended namespace are sent for a package too.

## Enhancement

None.

## Impact

- `internal/reconcile/modulepackage.go` and the watches of `internal/controller/modulepackage_controller.go`. No new right.
