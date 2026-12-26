## ADDED Requirements

### Requirement: An apply never starts a StatefulSet on another disk than the one that holds its data
Before the first write of an apply of a ModuleInstance or ModulePackage whose apply list holds a StatefulSet, the controller MUST judge the disks with the rule of the library (`opm/k8s/disks`). When the rule names a move, the controller MUST write nothing, delete nothing and prune nothing, and MUST leave the inventory and the record of the last apply as they are. No setting of the object lifts the refusal, and it never blocks a deletion.

#### Scenario: A named claim becomes a claim template
- **WHEN** a new version renders a claim template for a volume whose data is on a claim the StatefulSet mounts
- **THEN** `Ready` is `False` with reason `DiskRefused`, and the StatefulSet and the claim are unchanged, also with `spec.rollout.forceConflicts` and `spec.dataPolicy: Delete`

#### Scenario: The disk was moved
- **WHEN** the claim that held the data is gone and the new claim exists
- **THEN** the next reconcile applies the new version

#### Scenario: The way back
- **WHEN** an apply was refused and the earlier version is set again
- **THEN** it is applied

### Requirement: A refusal for a disk is reported as DiskRefused
When the rule for disks names a move, the controller MUST report `Ready=False` with reason `DiskRefused` and the library's message, cut so that the claim names and the docs page stay in. It MUST write one `Warning` event when the reason is new.

#### Scenario: The refusal is repeated
- **WHEN** the next reconcile refuses the same version again
- **THEN** `Ready` keeps the reason `DiskRefused` and no second event is written

### Requirement: The disks are read as the identity that applies
The controller MUST read the live StatefulSets and claims for the rule for disks as the identity that applies. A claim read that is answered Forbidden is given to the rule as unreadable. Any other failed read MUST stop the apply before its first write.

#### Scenario: The claims cannot be read for a moment
- **WHEN** a read of the claims fails with a server error
- **THEN** nothing is written and `Ready` is `False` with reason `ApplyFailed`
