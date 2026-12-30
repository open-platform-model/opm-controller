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
