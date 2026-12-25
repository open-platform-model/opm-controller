## MODIFIED Requirements

### Requirement: No-op detection
The `ReleaseReconciler` MUST detect no-op reconciliations, never while an apply is unfinished, when source artifact revision, config, render, and inventory digests all match the last applied values.

#### Scenario: All digests match
- **WHEN** source artifact digest, config digest, render digest, and inventory digest all match the last applied values
- **AND** every rendered object that exists is in `status.inventory` and none is adopted by another instance
- **THEN** the controller skips apply and prune, keeps `Ready=True`, and requeues with interval

#### Scenario: All digests match and an object was adopted by another instance
- **GIVEN** a Ready ModulePackage and an inventoried ConfigMap that a user annotates `opmodel.dev/adopt` with another instance's UUID
- **WHEN** a reconcile renders with matching digests
- **THEN** the ConfigMap is not written, `status.inventory` no longer lists it and `Ready` stays `True`

#### Scenario: Matching digests, an object to take in and an inventoried object being deleted
- **GIVEN** a Ready ModulePackage with matching digests, a rendered ConfigMap that exists outside `status.inventory` with the package's adopt annotation, and an inventoried ConfigMap that carries a deletion timestamp
- **WHEN** a reconcile renders
- **THEN** nothing is written and the package reports `Ready=False` with reason `ApplyRefused`
- **AND** once the inventoried ConfigMap is gone, the retry applies the render, creates it again and takes the other in

## ADDED Requirements

### Requirement: A ModulePackage records an apply as a ModuleInstance does
The ModulePackage reconciler MUST record an apply before its first write, keep the inventory of a failed apply and apply the whole render while an apply is unfinished, as `reconcile-loop-assembly` states for a ModuleInstance.

#### Scenario: The source goes back after a failed apply
- **GIVEN** a ModulePackage whose apply of a new artifact failed halfway
- **WHEN** the source serves the earlier artifact again
- **THEN** the whole render is applied and what the failed one added is pruned when `spec.prune` is true
