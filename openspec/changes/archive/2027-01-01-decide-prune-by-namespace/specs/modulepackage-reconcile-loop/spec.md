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

### Requirement: A reconcile that skips its render is not an attempt and patches only a changed Healthy condition
A reconcile that skips its render because its inputs are unchanged (`render-input-key`) is not an attempt. It judges health (`instance-health`) and MUST NOT patch anything but a changed `status.prune` (`prune-decision`) and the `Healthy` condition, which it patches only when the judgement changed it; it never writes the transient `Reconciling` condition the attempt set before the skip. It requeues after `spec.interval`, or sooner when health asks for it.

#### Scenario: A skipped interval patches nothing
- **WHEN** the interval requeue finds the package's inputs unchanged within the drift render interval, and the package is `Healthy=True` with reason `RolledOut` and still rolled out
- **THEN** no status patch is sent and the reconcile requeues after `spec.interval`

#### Scenario: A skipped interval records a changed health judgement
- **WHEN** the interval requeue skips the render and an inventory Deployment has lost its available replicas since the package was `RolledOut`
- **THEN** the only status change is `Healthy=False` with reason `NotRolledOut`, `Reconciling` is not written, and the reconcile requeues after the shorter of the health requeue and `spec.interval`
