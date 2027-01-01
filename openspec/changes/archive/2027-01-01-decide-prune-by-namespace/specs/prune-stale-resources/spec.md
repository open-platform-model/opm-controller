## MODIFIED Requirements

### Requirement: Prune executes only with an enabled prune, entries to remove and a valid client
As in requirement "The deletion-cleanup prune pass does not run while the release is stalled on DeletionSAMissing": prune MUST execute only when (a) the answer of the capability `prune-decision` is yes, (b) the inventory has entries to remove, and (c) a valid apply/prune client has been obtained. Condition (c) now explicitly excludes the controller's own client as a fallback on the deletion path.

#### Scenario: The controller's own client is not a fallback on the deletion path

- **WHEN** a valid apply/prune client has not been obtained on the deletion path
- **THEN** no prune executes and the controller's own client is not used as a fallback

### Requirement: spec.dataPolicy has no effect without spec.prune
For pruning and deletion, `spec.dataPolicy` MUST have no effect unless the answer of the capability `prune-decision` is yes, and the pair `dataPolicy: Delete` without `spec.prune` MUST be admitted, with a field description that says so. `spec.prune` MUST keep its meaning for every kind other than PersistentVolumeClaim.

#### Scenario: The field without prune deletes nothing
- **GIVEN** a ModuleInstance with `spec.dataPolicy: Delete` and no `spec.prune`, whose render drops a PersistentVolumeClaim
- **WHEN** the controller reconciles
- **THEN** no resource is deleted

#### Scenario: The namespace turns prune on
- **GIVEN** the same ModuleInstance in a namespace with `opmodel.dev/prune: "true"`
- **WHEN** the controller reconciles
- **THEN** the PersistentVolumeClaim is deleted

### Requirement: Objects left because prune is off are named
When an apply drops objects from the inventory while the answer of the capability `prune-decision` is no, the controller SHALL record one `Normal` event with reason `LeftBehind` that names them, at most ten and a count of the rest, and that names the setting that kept them: `spec.prune`, the annotation with its namespace, or that nothing says that they are deleted.

#### Scenario: An object leaves the render with prune off
- **WHEN** a render no longer holds an object of the inventory and prune is off
- **THEN** the object is not deleted and one event names it as one that may still be in the cluster

#### Scenario: The namespace kept it
- **GIVEN** an instance with `spec.prune: true` in namespace `shop` with `opmodel.dev/prune: "false"`
- **WHEN** a render no longer holds an object of the inventory
- **THEN** the event names the annotation and `shop`, and not `spec.prune` as the cause
