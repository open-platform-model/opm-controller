## MODIFIED Requirements

### Requirement: Deletion cleanup with prune enabled
When a ModuleInstance or a ModulePackage is deleted and the answer of the capability `prune-decision` is yes, the controller MUST delete every resource of `status.inventory.entries` that the delete verdict lets it delete, with the safety exclusions, and a core `PersistentVolumeClaim` only when `spec.dataPolicy` is `Delete`. What a terminating namespace takes along is not deleted.

#### Scenario: Delete all owned resources on CR deletion
- **GIVEN** a ModuleRelease with `spec.prune=true`, a non-zero `DeletionTimestamp`, and inventory entries for ConfigMap `foo` and Deployment `bar`
- **WHEN** the controller reconciles the resource
- **THEN** ConfigMap `foo` and Deployment `bar` are deleted from the cluster
- **AND** once every object the cleanup deleted is gone, the `releases.opmodel.dev/cleanup` finalizer is removed and the ModuleRelease deletion completes

#### Scenario: Safety exclusions during deletion
- **GIVEN** a ModuleRelease with `spec.prune=true`, a non-zero `DeletionTimestamp`, and inventory entries including a Namespace and a CRD
- **WHEN** the controller reconciles the resource
- **THEN** the Namespace and CRD are NOT deleted
- **AND** all other inventory entries are deleted
- **AND** the finalizer is removed once every object the cleanup deleted is gone, without waiting for the Namespace or the CRD

#### Scenario: Claims are kept on deletion by default
- **GIVEN** a ModuleInstance with `spec.prune=true`, no `spec.dataPolicy`, a non-zero `DeletionTimestamp`, and inventory entries for Deployment `media/jellyfin` and PersistentVolumeClaim `media/config`
- **WHEN** the controller reconciles the resource
- **THEN** the Deployment is deleted
- **AND** the PersistentVolumeClaim still exists in the cluster
- **AND** the cleanup finalizer is removed and the ModuleInstance deletion completes once the Deployment is gone, without waiting for the claim

#### Scenario: Claims are deleted on deletion when the instance opts out
- **GIVEN** the same ModuleInstance with `spec.dataPolicy=Delete`
- **WHEN** the controller reconciles the resource
- **THEN** the Deployment and the PersistentVolumeClaim are both deleted
- **AND** the cleanup finalizer is removed once both are gone

### Requirement: The inputs of the hold verdict
As in requirement "The cleanup finalizer follows the library's hold verdict": The verdict's inputs MUST be: prune from the answer of the capability `prune-decision`; force-orphan true only when the annotation `opm.dev/force-delete-orphan` is the literal `"true"`; the deleting identity as available, missing (the ServiceAccount does not exist) or failed (any other impersonation error).
**Source**: enhancement 0012 ("The library owns the whole deletion sequence but only the per-object verdict and the order for apply").

#### Scenario: Force-orphan is true only for the literal true
- **GIVEN** a ModuleInstance being deleted whose annotation `opm.dev/force-delete-orphan` is set to a value other than the literal `"true"`
- **WHEN** the hold verdict is asked
- **THEN** force-orphan is not true
