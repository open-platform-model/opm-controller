## MODIFIED Requirements

### Requirement: Deletion cleanup with prune enabled
When a ModuleRelease with `spec.prune=true` is deleted, the controller MUST delete every resource of `status.inventory.entries` that the delete verdict lets it delete, with the safety exclusions, and a core `PersistentVolumeClaim` only when `spec.dataPolicy` is `Delete`. What a terminating namespace takes along is not deleted.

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

### Requirement: The cleanup finalizer follows the library's hold verdict
The controller MUST remove the cleanup finalizer of a deleting ModuleInstance or ModulePackage only after `lifecycle.MayReleaseHold` said release for every plan of the cleanup, in this or an earlier reconcile of the deletion. The plans hold no claim that `spec.dataPolicy` keeps and no entry that a terminating namespace takes along.
**Source**: enhancement 0012.

#### Scenario: Prune disabled releases without a read
- **GIVEN** a ModuleInstance with `spec.prune=false` and a non-zero `DeletionTimestamp`
- **WHEN** the controller reconciles it
- **THEN** no object is read or deleted and the finalizer is removed

#### Scenario: A failed step holds the finalizer
- **GIVEN** a deletion cleanup in which the DELETE of one ConfigMap fails with a server error
- **WHEN** the reconcile ends
- **THEN** every other entry was still attempted
- **AND** the finalizer is still present and the cleanup is retried

#### Scenario: A missing ServiceAccount holds without a plan
- **GIVEN** a ModuleInstance being deleted whose inventory holds a Deployment, whose impersonated ServiceAccount does not exist, without the orphan annotation, and whose `Ready` condition carries no deletion wait reason
- **WHEN** the controller reconciles it
- **THEN** no object is read or deleted, the finalizer stays and `Ready` is False with reason `DeletionSAMissing`

#### Scenario: Force-orphan lifts only a missing ServiceAccount
- **GIVEN** a ModuleInstance being deleted with the annotation `opm.dev/force-delete-orphan=true`, whose ServiceAccount exists and whose cleanup has a failed step
- **WHEN** the reconcile ends
- **THEN** the finalizer is still present

#### Scenario: Only kept claims and a missing ServiceAccount
- **GIVEN** a ModuleInstance with `spec.prune=true` and no `spec.dataPolicy` being deleted, whose inventory holds only PersistentVolumeClaims and whose ServiceAccount does not exist
- **WHEN** the controller reconciles it
- **THEN** no object is read or deleted, the claims still exist and the finalizer is removed
- **AND** one `Warning` event with reason `DeletionUnconfirmed` is emitted and no event with reason `ClaimsKept`

#### Scenario: A claim the instance may delete still needs the ServiceAccount
- **GIVEN** the same instance with `spec.dataPolicy=Delete`
- **WHEN** the controller reconciles it
- **THEN** the finalizer stays and `Ready` is False with reason `DeletionSAMissing`

## ADDED Requirements

### Requirement: A terminating namespace releases what lies inside it
In a terminating namespace, the cleanup of a ModuleInstance or ModulePackage with `spec.prune: true` SHALL send no read and no delete for an entry of that namespace, and with nothing outside it to remove SHALL release the finalizer, whatever the ServiceAccount. An uncached read of the Namespace that is Forbidden SHALL count it as live.

#### Scenario: The ServiceAccount went first
- **WHEN** an instance in a terminating namespace has only objects of that namespace and its ServiceAccount is gone
- **THEN** the finalizer is released and no delete is sent

#### Scenario: The right to read the namespace is missing
- **WHEN** the read of the Namespace is refused
- **THEN** the cleanup behaves as in a live namespace

#### Scenario: The read of the namespace fails for another cause
- **WHEN** the read fails with a server error and the deletion has no record of a wait
- **THEN** the reconcile is retried and nothing is judged

#### Scenario: A cluster-scoped entry with a namespace
- **WHEN** the inventory records a cluster-scoped object with the terminating namespace
- **THEN** it counts as outside the namespace

#### Scenario: A kind that is no longer served
- **WHEN** the inventory names a kind that the API server does not serve
- **THEN** nothing is there to remove and the entry holds nothing

#### Scenario: The scope cannot be looked up
- **WHEN** the lookup of a kind's scope fails for another cause
- **THEN** the reconcile is retried and nothing is judged

### Requirement: Objects outside a terminating namespace are still pruned
In a terminating namespace the controller SHALL prune the entries outside it under the rules of a live one. When they cannot be removed because the ServiceAccount is missing or refused, the finalizer SHALL stay, and the `Ready` message SHALL name those objects, at most ten and a count of the rest, and the ways out.

#### Scenario: A cluster-scoped object can be removed
- **WHEN** the identity may delete the object outside the namespace
- **THEN** it is deleted and the finalizer is released once it is gone

#### Scenario: A cluster-scoped object cannot be removed
- **WHEN** the ServiceAccount is gone and the inventory holds a cluster-scoped object
- **THEN** the finalizer stays and the message names the object and `spec.prune=false`

### Requirement: The controller role may read a namespace and delete a claim
The controller's ClusterRole SHALL grant `get` on `namespaces`, and no other verb on them, and `delete` on `transformerregistrations`, in every form the role ships in.

#### Scenario: The role ships with both rights
- **WHEN** the manifests and the module data are generated
- **THEN** both hold the two rights
