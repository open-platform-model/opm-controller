## Purpose

Define what stops a provider abandoning its dependents: when a `TransformerRegistration` may not be deleted, when a provider's render may not be applied, and what each refusal tells the operator. Enhancement 0015 ("A transformer registration is a cluster-scoped CR, gated by the RBAC the operator already enforces" and "Shrinking `provides` while dependents exist is a removal, and is refused before the old claim is lost") treat deletion and shrinking as the same act through two doors; this capability governs both.

**The shrinking door is bounded to writes the controller makes.** The refusal site is the controller's own apply path: the provider's software and its claim are one rendered output, so the controller is their writer and declines to write any of it, which takes effect while the installed software and the accepted claim are still together. Neither of the alternatives was needed: a validating webhook would change the install surface this controller ships, and a hold-last-good fallback would give a claim two answers to what it provides. The cost is that a writer who is not the controller is outside the guarantee: editing a claim directly requires platform-admin RBAC, which ships unbound. A webhook would stack on top of this without undoing it, and is its own decision.

The mechanism by which dependents are counted is deliberately not specified: this capability states the guarantee rather than the machinery.

## Requirements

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

### Requirement: The dependent count is derived, never authored

The dependent count SHALL be derived from what instances actually demand, and SHALL NOT be read from any field a module author can write. A refusal SHALL be reproducible: the same cluster state SHALL yield the same count and the same verdict.

#### Scenario: The count reflects actual demand

- **WHEN** an instance stops demanding a contract and the claim is re-evaluated
- **THEN** the count falls accordingly, without an operator editing anything on the claim

#### Scenario: The verdict is stable

- **WHEN** a blocked deletion is re-evaluated with no change to instances
- **THEN** the same count and the same refusal are reported

### Requirement: Shrinking provides while dependents exist is refused before it takes effect
The controller SHALL refuse to apply a rendered `TransformerRegistration` that removes a contract from `spec.provides` while instances still demand that contract, and the refusal SHALL take effect while the previously accepted claim is still the stored one. A refusal that arrives after the new spec has replaced the accepted claim SHALL NOT be considered to satisfy this requirement: by then the old claim is gone and dependents are broken regardless of the reason reported.

#### Scenario: A shrinking upgrade is refused

- **WHEN** a provider module upgrade re-renders its claim with a contract dropped from `provides`, and instances still demand that contract
- **THEN** the claim stored in the cluster is unchanged, and the refusal names the dropped contracts and the dependent count

#### Scenario: The previously accepted claim keeps serving

- **WHEN** such an upgrade is refused
- **THEN** the claim that was accepted before the upgrade is still the effective one, and the instances demanding its contracts continue to render

#### Scenario: A non-shrinking upgrade passes untouched

- **WHEN** a provider upgrade re-renders its claim with the same contract set at a new catalog version
- **THEN** this requirement does not refuse it

#### Scenario: Dropping a contract nobody demands is allowed

- **WHEN** an upgrade removes a contract from `provides` that no instance demands
- **THEN** this requirement does not refuse it

#### Scenario: A provider that renders no claim is unaffected

- **WHEN** a module that renders no `TransformerRegistration` is upgraded
- **THEN** this requirement refuses nothing

### Requirement: The refusal of a shrink names the dropped contracts and the dependent count
As in requirement "Shrinking provides while dependents exist is refused before it takes effect": The refusal SHALL name the dropped contracts and the dependent count, matching the blocked delete's shape, since both are the same act through different doors.

#### Scenario: A refusal names the dropped contracts and the dependent count
- **WHEN** a rendered `TransformerRegistration` removes a contract from `spec.provides` while instances still demand that contract
- **THEN** the refusal names the dropped contracts and the dependent count, matching the blocked delete's shape

### Requirement: The guarantee against shrinking is bounded to writes the controller makes
As in requirement "Shrinking provides while dependents exist is refused before it takes effect": This guarantee is bounded to writes the controller makes. A `TransformerRegistration` written by another actor, which requires platform-admin RBAC the controller ships unbound, is outside it, and the controller SHALL NOT report a guarantee it does not hold.

#### Scenario: A claim written by another actor is outside the guarantee
- **WHEN** a `TransformerRegistration` is written by another actor
- **THEN** it is outside the guarantee, and the controller does not report a guarantee it does not hold

### Requirement: A refused shrink is reported on the ModuleInstance whose render produced the claim
The controller SHALL report a refused shrink on the `ModuleInstance` whose render produced the claim, naming the claim, the dropped contracts and the dependent count. The instance SHALL NOT report ready, and nothing of its render SHALL be applied, so a refused upgrade leaves the installed version whole.

#### Scenario: The instance names what was refused

- **WHEN** an upgrade is refused
- **THEN** the provider's `ModuleInstance` reports not ready, naming the claim, the dropped contracts and the dependent count

#### Scenario: The refusal clears when the cause does

- **WHEN** the instances demanding a dropped contract stop demanding it, and the provider is reconciled again
- **THEN** the upgrade applies and the instance converges, with no operator action on the claim

### Requirement: A refused shrink does not write the claim's own status
As in requirement "A refused shrink is reported on the ModuleInstance whose render produced the claim": The claim's own status SHALL NOT be written by this refusal. Acceptance owns the claim's conditions, and a claim whose stored spec was never replaced has nothing new to report.

#### Scenario: The claim's own verdict is untouched

- **WHEN** an upgrade is refused
- **THEN** the claim's conditions still describe the accepted claim, unchanged by the refusal

### Requirement: A changed claim is judged before anything of its render is applied
The controller SHALL judge a rendered claim that differs from the stored claim, or whose stored claim is not accepted for its spec, before it applies any object of the render, when the platform takes a build from the stored claim and instances demand a contract it provides. It SHALL use the rules of claim acceptance. It SHALL judge no other claim.

#### Scenario: An unchanged, accepted claim is not judged
- **WHEN** the rendered claim equals the stored claim and that claim is accepted for it
- **THEN** no catalog is acquired and the render is applied

#### Scenario: A claim that nothing depends on is not judged
- **WHEN** no instance demands a contract of the stored claim, or the platform takes no build from it
- **THEN** no catalog is acquired, no platform is read and the render is applied

#### Scenario: A new claim is not judged
- **WHEN** the cluster does not hold the rendered claim
- **THEN** the render is applied

#### Scenario: An accepted upgrade is applied
- **WHEN** the changed claim would be accepted and drops no demanded contract
- **THEN** the render is applied

### Requirement: A refused provider upgrade applies nothing while instances depend on the provider
When the changed claim would be refused, the platform takes a catalog build from the stored claim, and instances demand a contract the stored claim provides, the controller SHALL apply nothing of the render. It SHALL prune nothing and write only the instance's status.

#### Scenario: The installed version stays whole
- **WHEN** an upgrade is refused while another instance demands a contract of the provider
- **THEN** the provider's objects, the stored claim, the inventory, the applied digests and both identities are unchanged
- **AND** the instance is `Ready=False` with reason `ProviderUpgradeRefused`, naming the claim, the verdict and the dependents

#### Scenario: A refusal nobody depends on is applied
- **WHEN** the claim would be refused and no instance demands a contract of the provider
- **THEN** the render is applied, and the claim reconciler reports the refusal

#### Scenario: A claim that contributes nothing is applied
- **WHEN** the claim would be refused and the platform takes no build from the stored claim
- **THEN** the render is applied

#### Scenario: A repaired version goes through
- **WHEN** a later render holds a claim that would be accepted
- **THEN** it is applied with no other action

### Requirement: No verdict applies nothing
When a claim that has to be judged cannot be judged now, the controller SHALL apply nothing of the render, SHALL report reason `ProviderUpgradePending` and SHALL retry on the bounded backoff.

#### Scenario: The registry does not answer
- **WHEN** the catalog of the changed claim cannot be acquired for a transient registry failure
- **THEN** nothing is applied and the reconcile is retried

#### Scenario: There is no platform
- **WHEN** no platform has been generated
- **THEN** nothing is applied and the reconcile is retried

### Requirement: A render that drops a depended-on claim applies nothing
When a render no longer holds a claim that the instance's inventory records, the platform takes a build from the stored claim and other instances demand a contract it provides, the controller SHALL apply nothing of the render and SHALL report reason `DependentsRemain`. Deleting the instance is not such a render; requirement "Deleting a provider that is in use removes nothing" covers it.

#### Scenario: The claim is left out of an upgrade
- **WHEN** a new render holds no claim while another instance demands a contract of the recorded one
- **THEN** nothing is applied or pruned, and the refusal names the claim, the contracts and the dependents

#### Scenario: No other instance depends on the claim
- **WHEN** a new render holds no claim and no other instance demands a contract of it
- **THEN** the render is applied

### Requirement: The provider's own instance does not hold its upgrade for a dropped demand
The instance that renders the claim SHALL count as a dependent only for a contract that both its recorded demand and its new render hold.

#### Scenario: The new render drops the demand
- **WHEN** only the provider's own instance demands the lost contract and its new render no longer does
- **THEN** the render is applied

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

### Requirement: A terminating namespace removes the claim of its provider
A deletion in a terminating namespace SHALL NOT be held for the users of its provider, whose software goes with the namespace. With `spec.prune: true` the controller SHALL delete the claim that names the instance as provider with its own identity and release the guard finalizer; a claim it may not delete counts as any object outside the namespace. It SHALL name the users in a warning event on the claim.

#### Scenario: The namespace of a provider in use is deleted
- **WHEN** the namespace of a provider is deleted while another instance uses it
- **THEN** the claim is removed, the provider instance does not hold the namespace, and a warning event names the other instance

#### Scenario: Prune is off
- **WHEN** the namespace of a provider in use with `spec.prune: false` is deleted
- **THEN** the finalizer is released, the claim stays, and a warning event on it names the other instance

### Requirement: A skipped contract is no demand
A CLI-managed ModuleInstance MUST NOT count as a user of a provider for a contract that the annotation `module-instance.opmodel.dev/skipped-contracts` names. On a controller-managed instance the annotation MUST be ignored.

#### Scenario: Applied without the provider
- **WHEN** the only instance that demands a contract was applied by the CLI with that contract skipped
- **THEN** the provider of the contract can be deleted
