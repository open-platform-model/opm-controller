## Purpose

Defines how `spec.suspend` on a ModuleRelease stops reconciliation, which status is kept while suspended, how resume triggers a full reconcile, and that deletion cleanup still runs.

## Requirements

### Requirement: Suspended reconciliation is skipped
When `spec.suspend` is `true`, the controller MUST skip all reconcile phases and return without requeueing.

#### Scenario: Suspend skips reconciliation
- **GIVEN** a ModuleRelease with `spec.suspend=true`
- **WHEN** the controller reconciles the resource
- **THEN** phases 1-7 are not executed
- **AND** the controller returns without requeueing

### Requirement: Condition reflects suspended state
When suspended, the controller MUST set `Ready=False` with reason `Suspended`.

#### Scenario: Conditions during suspend
- **GIVEN** a ModuleRelease with `spec.suspend=true`
- **WHEN** the controller reconciles the resource
- **THEN** the `Ready` condition is `False` with reason `Suspended` and message "Reconciliation is suspended"
- **AND** the `Reconciling` condition is removed
- **AND** the `Stalled` condition is removed

### Requirement: Status preserved during suspend
Existing status fields MUST NOT be cleared when entering suspend.

#### Scenario: Inventory and digests preserved
- **GIVEN** a ModuleRelease with populated `status.inventory` and digest fields
- **WHEN** `spec.suspend` is set to `true` and the controller reconciles
- **THEN** `status.inventory`, all digest fields, and `status.history` remain unchanged

### Requirement: Resume triggers immediate reconcile
When `spec.suspend` transitions from `true` to `false` and the annotation `opmodel.dev/suspend` on the namespace does not suspend the instance, the controller MUST perform a full reconcile.

#### Scenario: Unsuspend triggers reconcile
- **GIVEN** a ModuleRelease with `spec.suspend=true` that was previously suspended, in a namespace that suspends nothing
- **WHEN** `spec.suspend` is set to `false`
- **THEN** the controller performs a full reconcile (phases 0-7)

### Requirement: Suspend does not block deletion
Deletion cleanup MUST proceed even when `spec.suspend=true`.

#### Scenario: Deletion during suspend
- **GIVEN** a ModuleRelease with `spec.suspend=true` and a non-zero `DeletionTimestamp`
- **WHEN** the controller reconciles the resource
- **THEN** deletion cleanup proceeds normally (the suspend check is bypassed for deletion)

### Requirement: An annotation on the namespace suspends its instances
A ModuleInstance MUST count as suspended when `spec.suspend` is `true`, or when the annotation `opmodel.dev/suspend` on the Namespace it is in is `"true"` or has a value that is not allowed. An instance that counts as suspended by the annotation MUST be treated as one with `spec.suspend: true`: nothing is rendered, applied or pruned, it is not requeued, and its status fields are preserved. An instance MUST NOT be able to opt out, and `spec.suspend: false` MUST NOT lift the annotation.

#### Scenario: A version change waits
- **GIVEN** an instance that was applied, in a namespace with `opmodel.dev/suspend: "true"`
- **WHEN** `spec.module.version` changes
- **THEN** nothing is rendered or applied, and the inventory and all `lastApplied*` fields keep their values

#### Scenario: An instance that arrives later waits
- **GIVEN** a namespace with `opmodel.dev/suspend: "true"`
- **WHEN** a ModuleInstance is created in it
- **THEN** none of its objects is created, and it reports `Suspended`

#### Scenario: The value false suspends nothing
- **WHEN** the annotation is `"false"` and `spec.suspend` is not set
- **THEN** the instance is reconciled as without the annotation

#### Scenario: Another namespace is not affected
- **WHEN** one namespace has `opmodel.dev/suspend: "true"`
- **THEN** an instance in another namespace is reconciled, also when its module installs objects into the suspended namespace

#### Scenario: A deletion goes on
- **WHEN** an instance in a suspended namespace is deleted
- **THEN** its deletion cleanup runs as without the annotation

### Requirement: A change of the annotation takes effect at once
The controller MUST watch Namespaces and reconcile the instances of a namespace when the meaning of its `opmodel.dev/suspend` or `opmodel.dev/prune` annotation changes. Any other change of a Namespace MUST NOT enqueue an instance, and neither MUST its creation or deletion. The controller MUST NOT enqueue an instance with `spec.owner: cli`.

#### Scenario: The annotation is set
- **GIVEN** a Ready instance that waits for its periodic reconcile
- **WHEN** `opmodel.dev/suspend: "true"` is set on its namespace
- **THEN** the instance reports `Suspended` without waiting for that reconcile

#### Scenario: The annotation is removed
- **GIVEN** an instance suspended only by the annotation, whose version changed meanwhile
- **WHEN** the annotation is removed or set to `"false"`
- **THEN** the instance is reconciled and the new version is applied

#### Scenario: An instance with its own suspend stays suspended
- **GIVEN** an instance with `spec.suspend: true` in a suspended namespace
- **WHEN** the annotation is removed
- **THEN** the instance stays suspended, and its message no longer names the namespace

#### Scenario: An unrelated change of the namespace
- **WHEN** a label or another annotation of the namespace changes
- **THEN** no instance is enqueued

### Requirement: No apply begins after the namespace was suspended
Immediately before its first write to the cluster, a reconcile MUST read the annotation again. When the namespace became suspended since the reconcile began, it MUST write no object, and MUST end as a reconcile of a suspended instance. An apply that has begun MAY finish.

#### Scenario: The annotation is set during the render
- **GIVEN** a reconcile that renders, or waits for its turn to render
- **WHEN** `opmodel.dev/suspend: "true"` is set on the namespace before the first write
- **THEN** nothing is applied, the instance reports `Suspended`, and no failed or successful attempt is recorded

#### Scenario: A reconcile request during that render is kept
- **GIVEN** a reconcile request that such a reconcile was to act on
- **WHEN** the annotation is removed
- **THEN** the request is acted on

### Requirement: The Ready message names what suspends
The message of `Ready=False/Suspended` MUST name the annotation and the namespace when the annotation suspends, `spec.suspend` and the annotation when both do, and MUST stay "Reconciliation is suspended" when only `spec.suspend` does. When the value of the annotation is not allowed, the message MUST show the value, shortened when it is long, and name the allowed ones.

#### Scenario: Only the annotation
- **WHEN** an instance in namespace `shop` is suspended only by the annotation
- **THEN** the message is "Reconciliation is suspended by the annotation opmodel.dev/suspend on the namespace shop"

#### Scenario: Both causes
- **WHEN** `spec.suspend` is `true` too
- **THEN** the message names `spec.suspend` and the annotation with the namespace

#### Scenario: A value that is not allowed
- **WHEN** the annotation is `ture`, `True` or empty
- **THEN** the instance is suspended, and the message shows the value and says that `"true"` and `"false"` are allowed

#### Scenario: A very long value
- **WHEN** the annotation holds a value of 100 kilobytes
- **THEN** the status is still written, with the beginning of the value

### Requirement: Nothing is applied when the namespace cannot be read
When the controller cannot read the Namespace of an instance, it MUST NOT apply, restore or prune anything for it, and MUST try again. A Namespace that the API server says does not exist has no annotation.

#### Scenario: The read fails
- **WHEN** the read of the Namespace fails with a server error
- **THEN** nothing is written to the cluster for the instance and the reconcile is retried

#### Scenario: The copy in memory does not know the namespace yet
- **GIVEN** a namespace created with `opmodel.dev/suspend: "true"` together with an instance in it
- **WHEN** the instance is reconciled before the controller's copy holds the namespace
- **THEN** the controller asks the API server and the instance is suspended
