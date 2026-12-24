## MODIFIED Requirements

### Requirement: A claim with dependents cannot be deleted

The controller SHALL prevent deletion of a `TransformerRegistration` while instances depend on contracts it provides, and SHALL report the refusal on the claim naming how many depend on it. The block SHALL be released once no dependents remain, so a claim never becomes permanently undeletable. The claim's provider instance SHALL NOT count while it is being deleted, and a forced delete of it releases the block.

#### Scenario: Deleting a depended-on claim is blocked

- **WHEN** an active claim is deleted while instances demand a contract it provides
- **THEN** the object is not removed, and its status names the dependent count

#### Scenario: The block releases when dependents go away

- **WHEN** the last dependent stops demanding the claim's contracts
- **THEN** the pending deletion completes without further operator action

#### Scenario: A claim nothing depends on deletes immediately

- **WHEN** a claim with no dependents is deleted
- **THEN** it is removed without a block

### Requirement: A render that drops a depended-on claim applies nothing
When a render no longer holds a claim that the instance's inventory records, the platform takes a build from the stored claim and other instances demand a contract it provides, the controller SHALL apply nothing of the render and SHALL report reason `DependentsRemain`. Deleting the instance is not such a render; requirement "Deleting a provider that is in use removes nothing" covers it.

#### Scenario: The claim is left out of an upgrade
- **WHEN** a new render holds no claim while another instance demands a contract of the recorded one
- **THEN** nothing is applied or pruned, and the refusal names the claim, the contracts and the dependents

#### Scenario: No other instance depends on the claim
- **WHEN** a new render holds no claim and no other instance demands a contract of it
- **THEN** the render is applied

## ADDED Requirements

### Requirement: Deleting a provider that is in use removes nothing
While a ModuleInstance whose own deletion has not started demands a contract of a claim that contributes a catalog, in the inventory of a deleting instance that the claim names as provider, the controller SHALL delete nothing of that instance and keep its finalizer, whatever `spec.prune`. It SHALL report `Ready=False` with reason `DependentsRemain`, naming at most ten users as namespace/name, a count of the rest, and how to go on.

#### Scenario: A provider in use is deleted
- **WHEN** the instance of a provider is deleted while another instance demands one of its contracts
- **THEN** the provider's objects and its claim stay, and the instance names the other instance

#### Scenario: The last user goes
- **WHEN** the last dependent is gone
- **THEN** the deletion of the provider runs to its end with no other action, without waiting for the long recheck

#### Scenario: A user is being deleted too
- **WHEN** the deletion of every dependent is under way
- **THEN** the provider's deletion is not held

#### Scenario: A user whose own deletion is held
- **WHEN** a dependent is being deleted and reports `DependentsRemain` itself
- **THEN** it still counts

#### Scenario: A claim that contributes nothing
- **WHEN** the claim of a deleting provider is refused
- **THEN** no instance counts as its user

#### Scenario: Prune is off
- **WHEN** the instance of a provider in use has `spec.prune: false` and is deleted
- **THEN** it is held, and its finalizer, its objects and its claim stay

#### Scenario: The orphan annotation overrides
- **WHEN** `opm.dev/force-delete-orphan: "true"` is set, and prune is off or the ServiceAccount is gone
- **THEN** the finalizer is released with nothing deleted, and a warning event names the users

### Requirement: A forced provider delete runs to the end
The annotation `opmodel.dev/force-provider-delete: "true"` on a ModuleInstance that is being deleted SHALL make the controller delete the instance's objects although others depend on its provider, and release the guard finalizer of the claim it deletes. The controller SHALL record a warning event that names the instances that lose their provider. Any other value of the annotation SHALL count as absent. Setting it SHALL take effect without waiting for a recheck.

#### Scenario: The delete is forced
- **WHEN** the annotation is set on a held deletion
- **THEN** the provider's objects and its claim are deleted, the instance is removed, and a warning event names the dependents

#### Scenario: A forced delete with prune off
- **WHEN** the annotation is set on a held deletion with `spec.prune: false`
- **THEN** the instance is removed with its objects left in place, and a warning event names the dependents
