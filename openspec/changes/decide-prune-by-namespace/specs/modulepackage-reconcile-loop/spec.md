## MODIFIED Requirements

### Requirement: Finalizer and deletion cleanup
The `ReleaseReconciler` MUST register a finalizer on Release CRs and clean up owned resources on deletion.

#### Scenario: Deletion with prune enabled
- **WHEN** a Release CR is deleted and the answer of the capability `prune-decision` is yes
- **THEN** the controller prunes all inventory entries, then removes the finalizer

#### Scenario: Deletion with prune disabled
- **WHEN** a Release CR is deleted and the answer of the capability `prune-decision` is no
- **THEN** the controller removes the finalizer without pruning (orphans resources)

### Requirement: A change of the annotation reaches the packages at once
The controller MUST reconcile the packages of a namespace when the meaning of its `opmodel.dev/suspend` or `opmodel.dev/prune` annotation changes, and MUST NOT enqueue one for any other change of the Namespace.

#### Scenario: The annotation is removed
- **GIVEN** a package suspended only by the annotation, whose source moved meanwhile
- **WHEN** the annotation is removed
- **THEN** the package is reconciled without waiting for `spec.interval`, and the newest revision is applied

#### Scenario: A package with its own suspend stays suspended
- **WHEN** the annotation is removed and the package has `spec.suspend: true`
- **THEN** the package stays suspended, and its message no longer names the namespace
