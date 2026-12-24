## MODIFIED Requirements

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

### Requirement: A refused shrink is reported on the ModuleInstance whose render produced the claim
The controller SHALL report a refused shrink on the `ModuleInstance` whose render produced the claim, naming the claim, the dropped contracts and the dependent count. The instance SHALL NOT report ready, and nothing of its render SHALL be applied, so a refused upgrade leaves the installed version whole.

#### Scenario: The instance names what was refused

- **WHEN** an upgrade is refused
- **THEN** the provider's `ModuleInstance` reports not ready, naming the claim, the dropped contracts and the dependent count

#### Scenario: The refusal clears when the cause does

- **WHEN** the instances demanding a dropped contract stop demanding it, and the provider is reconciled again
- **THEN** the upgrade applies and the instance converges, with no operator action on the claim

## ADDED Requirements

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
When a render no longer holds a claim that the instance's inventory records, the platform takes a build from the stored claim and other instances demand a contract it provides, the controller SHALL apply nothing of the render and SHALL report reason `DependentsRemain`. Deleting the instance is not such a render.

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
