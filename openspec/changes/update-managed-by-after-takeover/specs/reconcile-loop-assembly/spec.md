## MODIFIED Requirements

### Requirement: No-op detection
The reconciler MUST detect no-op reconciliations and skip apply/prune when nothing changed. A reconcile is a no-op only when every digest matches, no restorable rendered object is missing from the cluster (`drift-detection`, "A missing object is restored"), no rendered object that the apply verdict allows exists outside `status.inventory` ("An allowed object outside the inventory is taken in"), and no managed-by label has to be updated (`module-instance-ownership`).

#### Scenario: All digests match
- **WHEN** source, config, render, and inventory digests all match the last applied values
- **AND** no restorable rendered object is missing from the cluster
- **AND** every rendered object that exists is in `status.inventory` or is adopted by another instance
- **AND** no object of the inventory carries the managed-by value of another OPM runtime
- **THEN** the controller skips apply and prune, keeps `Ready=True`, and does not record a new history entry

#### Scenario: All digests match and an object is missing
- **WHEN** all four digests match the last applied values and a restorable rendered object does not exist on the cluster
- **THEN** the controller applies the missing object, prunes nothing, and records a history entry

### Requirement: An allowed object outside the inventory is taken in
When a rendered object exists, is not in `status.inventory`, and the apply verdict allows it, the reconciler MUST apply it and MUST record it in `status.inventory` in the same reconcile, also when every digest is unchanged. With unchanged digests a ModuleInstance MUST apply only such objects and the restorable missing objects, as a restore does, and MUST NOT rewrite an object of the inventory, except to update its managed-by label. Source: enhancement 0012, the apply guard.

#### Scenario: An adopted object is taken in on unchanged digests
- **GIVEN** a Ready ModuleInstance whose render names a ConfigMap it let go earlier, and a user who sets the ConfigMap's `opmodel.dev/adopt` annotation to this instance's UUID
- **WHEN** a reconcile renders with unchanged digests
- **THEN** the ConfigMap is applied and listed in `status.inventory`
- **AND** no other existing object is written

#### Scenario: A kept claim is taken back
- **GIVEN** a PersistentVolumeClaim that a prune kept, so it is out of the inventory and carries this instance's labels, and a render that names it again
- **WHEN** the controller reconciles
- **THEN** the claim is applied and listed in `status.inventory`

### Requirement: An expired Job entry leaves the inventory
A ModuleInstance reconcile whose digests are unchanged MUST remove the entries of expired Jobs (`drift-detection`, "An expired Job leaves the inventory") from `status.inventory.entries`, on a `NoOp`, on a restore and on an apply that updates the managed-by label.

#### Scenario: An expired Job leaves the inventory without an apply
- **WHEN** a reconcile renders with unchanged digests, sends no apply, and a rendered Job that sets `ttlSecondsAfterFinished` does not exist
- **THEN** `status.inventory.entries` no longer lists the Job
- **AND** the next reconcile with unchanged digests is a `NoOp`
