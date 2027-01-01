## ADDED Requirements

### Requirement: An annotation on the namespace suspends its packages
A ModulePackage MUST count as suspended when `spec.suspend` is `true`, or when the annotation `opmodel.dev/suspend` on the Namespace it is in is `"true"` or has a value that is not allowed. The message of `Ready=False/Suspended` MUST be the one a ModuleInstance has for the same cause. The annotation on a namespace into which the package installs objects MUST NOT count. A deletion MUST go on.

#### Scenario: A new revision waits
- **GIVEN** a package that was applied, in a namespace with `opmodel.dev/suspend: "true"`
- **WHEN** its source gets a new artifact
- **THEN** nothing is fetched, rendered or applied, and the inventory and all `lastApplied*` fields keep their values

#### Scenario: A package that arrives later waits
- **WHEN** a ModulePackage is created in a suspended namespace
- **THEN** none of its objects is created, and it reports `Suspended` and names the namespace

#### Scenario: The annotation is on the target namespace
- **GIVEN** a package in `flux-system` that installs into `shop`
- **WHEN** `shop` has `opmodel.dev/suspend: "true"`
- **THEN** the package is reconciled as without the annotation

#### Scenario: A deletion goes on
- **WHEN** a package in a suspended namespace is deleted
- **THEN** its deletion cleanup runs as without the annotation

### Requirement: A change of the annotation reaches the packages at once
The controller MUST reconcile the packages of a namespace when the meaning of its `opmodel.dev/suspend` annotation changes, and MUST NOT enqueue one for any other change of the Namespace.

#### Scenario: The annotation is removed
- **GIVEN** a package suspended only by the annotation, whose source moved meanwhile
- **WHEN** the annotation is removed
- **THEN** the package is reconciled without waiting for `spec.interval`, and the newest revision is applied

#### Scenario: A package with its own suspend stays suspended
- **WHEN** the annotation is removed and the package has `spec.suspend: true`
- **THEN** the package stays suspended, and its message no longer names the namespace

### Requirement: No apply of a package begins after the namespace was suspended
Immediately before the first write of a package to the cluster, the reconcile MUST read the annotation again. When it suspends now, or the namespace cannot be read, no object MUST be written and no attempt recorded.

#### Scenario: The annotation is set during the render
- **WHEN** the annotation is set after the reconcile began and before its first write
- **THEN** nothing is applied, the package reports `Suspended`, and a reconcile request stays pending

#### Scenario: The namespace cannot be read
- **WHEN** a read of the Namespace fails with a server error
- **THEN** nothing is written to the cluster for the package and the reconcile is retried

## MODIFIED Requirements

### Requirement: Suspend check
The `ReleaseReconciler` MUST skip reconciliation when `spec.suspend` is true or the annotation `opmodel.dev/suspend` on the namespace suspends the package.

#### Scenario: Suspended release
- **WHEN** `spec.suspend` is true
- **THEN** the controller sets condition reason `Suspended` and returns without requeue

#### Scenario: Resume from suspend
- **WHEN** `spec.suspend` changes from true to false and the annotation does not suspend the package
- **THEN** the controller emits a resume event and proceeds with normal reconciliation
