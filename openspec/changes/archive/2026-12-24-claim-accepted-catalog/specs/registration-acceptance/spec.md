## ADDED Requirements

### Requirement: The claim records the catalog build of its last acceptance

Acceptance SHALL write `status.acceptedCatalog`, the `catalog` and `version` of the spec it judged, in the same status write as the verdict. A refusal SHALL remove it. A deferred verdict and a held verdict SHALL leave it as it was. The field is therefore absent on a claim that is not accepted. A claim accepted before the controller recorded the field has none until it is accepted again.

#### Scenario: Acceptance records the build

- **WHEN** a claim is accepted
- **THEN** `status.acceptedCatalog` carries the claim's `spec.catalog` and `spec.version`

#### Scenario: A refusal removes the record and the next acceptance writes it again

- **WHEN** an accepted claim is edited and refused, and a later judgement accepts it
- **THEN** `status.acceptedCatalog` is absent after the refusal and carries the new build after the acceptance

#### Scenario: A waiting edit keeps the record

- **WHEN** an accepted claim's `spec.version` is changed and its reconcile finds no generated platform
- **THEN** `status.acceptedCatalog` keeps the earlier version

### Requirement: A claim keeps holding the catalog it contributes while an edit is not accepted

A claim that contributes a catalog to the platform SHALL hold that catalog against a second claim, also when its `spec.catalog` now names another one. The order between the two claims is the order of "A second claim for a provider catalog is refused naming the claimant".

#### Scenario: An unjudged move does not free the old catalog

- **WHEN** an active claim's `spec.catalog` is changed, the edit is not yet judged, and a newer claim for the old catalog is judged
- **THEN** the newer claim is refused with reason `DuplicateClaim`, naming the first claim

### Requirement: A catalog that is leaving the platform is not another provider

A catalog that the held platform package took from a claim, that no other claim contributes now and that the `Platform` does not subscribe with registration enabled, SHALL NOT count as a provider when a claim is judged: the next package does not carry it. So a claim can move to another catalog with the same contracts, another major included, without being refused against the catalog it leaves. An enabled subscription of that catalog keeps it on the platform, and it SHALL count.

#### Scenario: A move to another catalog is accepted

- **WHEN** an active claim's `spec.catalog` is changed to another catalog with the same contracts, and the platform package still takes the old catalog from the claim
- **THEN** the claim is accepted at the first judgement, and stays accepted when judged again before the package is regenerated

#### Scenario: An enabled subscription of the old catalog still conflicts

- **WHEN** the old catalog is also an enabled entry of `Platform.spec.registry`
- **THEN** the moved claim is refused with reason `ContractSubscribed`, naming the old catalog

#### Scenario: A catalog another claim contributes still conflicts

- **WHEN** another claim contributes the old catalog too
- **THEN** the moved claim is refused with reason `ContractSubscribed`

## MODIFIED Requirements

### Requirement: A transient registry failure leaves an accepted claim's verdict as it was
When the acquisition of the claimed catalog fails with a transient registry failure, a claim whose `status.accepted` is true, whose `status.observedGeneration` equals its `metadata.generation` and whose accepted build is the one its spec names SHALL keep its verdict: `status.accepted`, `status.acceptedCatalog`, `status.active`, the `Active` condition and a `Ready` condition that reports the acceptance SHALL stay as they were.

#### Scenario: An accepted, active claim survives an unreachable registry

- **WHEN** an accepted and active claim is reconciled while the registry cannot be reached and the catalog is not in the module cache
- **THEN** `status.accepted` and `status.active` stay true, `Ready` stays `True` with reason `Accepted`, and `Active` stays `True`
- **AND** the claim reports `Reconciling=True` with reason `CatalogUnresolved`, a Warning event carries the registry error, and the claim is requeued after about 5 seconds

### Requirement: An edited claim is refused, not held
A claim edited after its verdict SHALL be refused, not held: its acceptance is for another spec. It counts as edited when `status.observedGeneration` is behind `metadata.generation`, or when `spec.catalog` or `spec.version` differs from the accepted build (`0.1.0` and `v0.1.0` do not differ).

#### Scenario: An edited claim is refused, not held

- **WHEN** an accepted and active claim's `spec.version` is changed and its next reconcile cannot reach the registry
- **THEN** the claim is refused with reason `CatalogUnresolved`, naming the new version, and `status.accepted` is false

#### Scenario: An edit whose first judgement was deferred is not held

- **WHEN** an accepted and active claim's `spec.version` is changed, its first reconcile finds no generated platform, and its next one cannot reach the registry
- **THEN** the claim is refused with reason `CatalogUnresolved` and `status.accepted` is false
