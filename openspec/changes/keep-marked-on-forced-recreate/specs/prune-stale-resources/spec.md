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
