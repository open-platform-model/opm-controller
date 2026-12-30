## ADDED Requirements

### Requirement: The description of spec.rollout.forceConflicts names the mark
The description of `spec.rollout.forceConflicts` MUST say that an object marked with `opmodel.dev/keep` is not deleted and created again, and that nothing of the render is applied then.

#### Scenario: The description is read
- **WHEN** the description of `spec.rollout.forceConflicts` is read in `kubectl explain` or the resource reference
- **THEN** it names the annotation `opmodel.dev/keep` and says that such an object is not deleted

## MODIFIED Requirements

### Requirement: spec.dataPolicy governs the forced recreate of spec.rollout.forceConflicts
`spec.dataPolicy` MUST also govern the forced recreate of `spec.rollout.forceConflicts`, whatever `spec.prune` says: with `Keep` or no value the controller does not delete and recreate a PersistentVolumeClaim, and with `Delete` it does, unless the claim is marked with `opmodel.dev/keep`.

#### Scenario: The forced recreate follows the field without prune
- **GIVEN** a ModuleInstance with `spec.rollout.forceConflicts: true`, no `spec.prune` and no `spec.dataPolicy`, whose render changes an immutable field of a live PersistentVolumeClaim
- **WHEN** the controller reconciles
- **THEN** the claim is kept with its UID

### Requirement: A released claim is never deleted
A PersistentVolumeClaim of the inventory that carries no `module-instance.opmodel.dev/name` label was released by its user, whatever other labels it carries. The controller MUST NOT delete it on prune, on deletion or for a forced recreate, whatever `spec.dataPolicy` says. A prune or a deletion MUST name it as left in place. A forced recreate that needs to delete it MUST apply nothing and report `ClaimConflict`, or `ApplyFailed` for a marked claim.

#### Scenario: The label was taken after a copy
- **WHEN** the user removed the instance name label from a claim in the inventory and `spec.dataPolicy` is `Delete`
- **THEN** the prune of the next version leaves the claim in place

#### Scenario: Both instance labels were taken
- **WHEN** the user removed the name and the UUID label of the instance from a claim in the inventory and `spec.dataPolicy` is `Delete`
- **THEN** neither a prune nor the deletion of the instance deletes it
