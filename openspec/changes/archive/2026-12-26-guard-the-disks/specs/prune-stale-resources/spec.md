## ADDED Requirements

### Requirement: A released claim is never deleted
A PersistentVolumeClaim that carries the instance UUID label and no `module-instance.opmodel.dev/name` label was released by its user. The controller MUST NOT delete it on prune, on the deletion of the instance, or for a forced recreate, whatever `spec.dataPolicy` says. A prune or a deletion MUST name it as left in place. A forced recreate that needs to delete it MUST apply nothing and report `ClaimConflict`.

#### Scenario: The label was taken after a copy
- **WHEN** the user removed the instance name label from a claim in the inventory and `spec.dataPolicy` is `Delete`
- **THEN** the prune of the next version leaves the claim in place
