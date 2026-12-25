## ADDED Requirements

### Requirement: An apply is recorded before its first write
Before the first write of an apply of the whole render, the reconciler MUST store in one status write `status.applyStartedAt` and, in `status.inventory`, the union of the entries it held and the objects about to be applied. It MUST send no apply when that write fails. `status.applyStartedAt` MUST be cleared only by a reconcile whose apply and prune succeeded. A restore of missing objects records its objects and sets no mark. A reconcile that applies nothing writes neither.

#### Scenario: The controller stops during an apply
- **GIVEN** a controller that stops after it stored the record
- **WHEN** the next controller reconciles the object
- **THEN** it applies the whole render, also when every digest matches, and clears `status.applyStartedAt`

#### Scenario: A failed apply of an earlier controller
- **GIVEN** a status without `applyStartedAt` whose apply or prune failure counter is above zero and whose attempted render digest is not the applied one
- **WHEN** the controller reconciles
- **THEN** it treats the apply as unfinished

### Requirement: A finished task is not run again
`status.tasks` MUST record, for each batch/v1 Job that was created or updated without error, the render digest of an object that holds only its apiVersion, kind, name, namespace and whole spec; a record stays over an apply that did not write the Job and goes when the Job leaves the render. A missing Job with `ttlSecondsAfterFinished` MUST NOT be created while the rendered digest equals its record, or, without a record, while the whole render digest equals the last applied one.

#### Scenario: A rollback after the task has run
- **GIVEN** an expired Job whose spec a failed version did not change
- **WHEN** the whole render is applied again
- **THEN** the Job is not created

### Requirement: The inventory lists what can exist
After a successful apply (and prune, if enabled) `status.inventory` MUST list the rendered set. After an apply or prune that failed, it MUST keep the union stored before the apply, without the entries of objects that a read as the applying identity answers with NotFound or with a kind that is not served, and without the added entries of objects that no OPM runtime manages. An entry that cannot be read MUST stay.

#### Scenario: Partial failure keeps what was created
- **WHEN** an apply creates one object and is refused for another
- **THEN** `status.inventory` lists the first and not the second
- **AND** a delete of the object with `spec.prune: true` deletes the first

#### Scenario: The prune fails
- **WHEN** apply succeeds but prune fails
- **THEN** `status.inventory` lists the new objects and the stale objects that still exist

## MODIFIED Requirements

### Requirement: No-op detection
The reconciler MUST detect no-op reconciliations and skip apply/prune when nothing changed. A reconcile is a no-op only when no apply is unfinished, every digest matches, no restorable rendered object is missing from the cluster (`drift-detection`, "A missing object is restored"), no rendered object that the apply verdict allows exists outside `status.inventory` ("An allowed object outside the inventory is taken in"), and no managed-by label has to be updated (`module-instance-ownership`).

#### Scenario: All digests match
- **WHEN** source, config, render, and inventory digests all match the last applied values
- **AND** no restorable rendered object is missing from the cluster
- **AND** every rendered object that exists is in `status.inventory` or is adopted by another instance
- **AND** no object of the inventory needs an update of its managed-by label
- **THEN** the controller skips apply and prune, keeps `Ready=True`, and does not record a new history entry

#### Scenario: All digests match and an object is missing
- **WHEN** all four digests match the last applied values and a restorable rendered object does not exist on the cluster
- **THEN** the controller applies the missing object, prunes nothing, and records a history entry

#### Scenario: A rollback after a failed apply
- **GIVEN** a ModuleInstance whose apply of a new version failed after it wrote some objects
- **WHEN** the spec goes back to the last applied version, so that every digest matches the last applied values
- **THEN** the whole render is applied, and what only the failed version created is pruned when `spec.prune` is true

### Requirement: Every reconcile attempt ends with a status patch
The reconciler MUST patch `ModuleRelease.status` at the end of every reconcile attempt, including `NoOp`. On meaningful outcomes (`Applied`, `AppliedAndPruned`, `FailedTransient`, `FailedStalled`), the patch SHALL update conditions, `lastAttempted*`, `lastApplied*` (on success), `inventory` (on success, and before and after an apply as "The inventory lists what can exist" says), history, failure counters, and `nextRetryAt`.

#### Scenario: Status updated on failure
- **WHEN** a phase fails
- **THEN** status conditions, `lastAttempted*` fields, `failureCounters`, and
  `nextRetryAt` are updated

### Requirement: A refused or failed reconcile keeps the inventory
A reconcile that is refused by the apply verdict, or that fails before the record of an apply, MUST NOT change `status.inventory`. An apply or prune that fails changes it only as "The inventory lists what can exist" says.

#### Scenario: A refused reconcile keeps the inventory
- **WHEN** the apply verdict refuses a reconcile
- **THEN** `status.inventory` holds the entries it held before

## REMOVED Requirements

### Requirement: The inventory is replaced only after a full success
**Reason**: It left the objects of a failed apply recorded nowhere.
**Migration**: "The inventory lists what can exist".
