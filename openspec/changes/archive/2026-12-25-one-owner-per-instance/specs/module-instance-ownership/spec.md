## ADDED Requirements

### Requirement: An instance identity has one owner
An object MUST NOT apply an identity it does not own while another object in the cluster owns it. It MUST report `Ready=False` with reason `DuplicateOwner`, not stalled, name the other object by kind, namespace and name, record neither identity nor inventory, and retry on the bounded backoff. An object owns an identity when its status records it with inventory entries or an unfinished apply. The check and the first record MUST be one step.

#### Scenario: A second owner
- **GIVEN** a Ready ModuleInstance and a ModulePackage that renders the same identity
- **WHEN** the package is reconciled
- **THEN** it applies nothing and reports `DuplicateOwner`

#### Scenario: The owner goes
- **GIVEN** a refused object
- **WHEN** the owner is deleted with `spec.prune: false`
- **THEN** the next reconcile of the refused object applies, and no object was deleted

#### Scenario: Two start at once
- **WHEN** two objects that render one identity are reconciled at the same time
- **THEN** exactly one applies, and it stays the owner at every later reconcile

### Requirement: Two existing owners take nothing from each other
Where two objects own one identity, both MUST go on as before, the `Ready` message of each MUST name the other, and no prune or deletion cleanup MUST delete an object that another ModuleInstance or ModulePackage lists, whatever its identity, unless that one is being deleted with `spec.prune: true` or the object's adopt annotation names this instance. The check for users of a provider MUST see the whole inventory.

#### Scenario: One of two owners is deleted
- **GIVEN** two owners of one identity that list the same ConfigMap
- **WHEN** one is deleted with `spec.prune: true`
- **THEN** the ConfigMap stays and a `LeftBehind` event is recorded
