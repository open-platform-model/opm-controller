## MODIFIED Requirements

### Requirement: Two existing owners take nothing from each other
Where two objects own one identity, both MUST go on as before, the `Ready` message of each MUST name the other, and no prune or deletion cleanup MUST delete an object that another ModuleInstance or ModulePackage lists, whatever its identity, unless that one is being deleted with its own objects, by the settings of its own record and namespace, or the object's adopt annotation names this instance. The check for users of a provider MUST see the whole inventory.

#### Scenario: One of two owners is deleted
- **GIVEN** two owners of one identity that list the same ConfigMap
- **WHEN** one is deleted with `spec.prune: true`
- **THEN** the ConfigMap stays and a `LeftBehind` event is recorded

#### Scenario: The other one is being deleted from a protected namespace
- **GIVEN** two instances in the namespaces `shop` and `lab` that list the same ConfigMap, both with `spec.prune: true`, and `opmodel.dev/prune: "false"` on `shop`
- **WHEN** both are being deleted, and the one in `lab` is cleaned up while the record in `shop` still exists
- **THEN** the ConfigMap stays, because the instance in `shop` keeps its objects

#### Scenario: The namespace of the other one cannot be read
- **WHEN** both are being deleted and the namespace of the other one cannot be read
- **THEN** nothing is deleted and the reconcile is retried

### Requirement: A CLI-owned instance is acknowledged with Ready Unknown and no other status
On a non-deleting `ModuleInstance` with `spec.owner == cli`, the controller MUST set `Ready: Unknown` with reason `ManagedExternally` and MUST NOT write any other status field, except to remove `status.prune`: it MUST NOT set `status.observedGeneration`, and MUST NOT modify `status.inventory`, the `lastApplied*` digests, `instanceUUID`, or any field the CLI writes.
The acknowledgement MUST be idempotent: reconciling an already-acknowledged instance MUST produce no status change.

#### Scenario: No observedGeneration and no CLI-written status is touched

- **GIVEN** a `ModuleInstance` with `spec.owner == cli` carrying CLI-written `status.inventory` and `lastApplied*` digests
- **WHEN** the controller reconciles it
- **THEN** `status.observedGeneration` is not set by the controller
- **AND** `status.inventory`, the `lastApplied*` digests, and `instanceUUID` are unchanged

#### Scenario: Re-acknowledgement is a no-op

- **GIVEN** a `ModuleInstance` with `spec.owner == cli` already carrying `Ready: Unknown / ManagedExternally`
- **WHEN** the controller reconciles it again (e.g. after a requeue or an informer resync)
- **THEN** the resulting status patch is empty and no condition transition timestamp changes
