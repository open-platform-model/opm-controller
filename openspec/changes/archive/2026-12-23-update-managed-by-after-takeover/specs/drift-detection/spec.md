## MODIFIED Requirements

### Requirement: Drift detection is informational only
Drift detection MUST NOT trigger automatic correction in v1alpha1. Creating a rendered object that does not exist ("A missing object is restored") is not a correction of drift: it never applies an object that exists. One label difference is corrected: a managed-by label that names another OPM runtime on the instance's own object (`module-instance-ownership`). Every other difference of that label is drift.

#### Scenario: Drifted resources are not re-applied
- **GIVEN** a ModuleRelease with detected drift and unchanged digests (no-op)
- **AND** no restorable rendered object is missing from the cluster
- **AND** no object of the inventory needs an update of its managed-by label
- **WHEN** the controller completes Phase 4
- **THEN** Phase 5 (Apply) is skipped (no-op behavior preserved)
- **AND** `Drifted=True` condition remains set
- **AND** `Ready=True` is preserved (drift is not a failure)

#### Scenario: A restore leaves drifted resources alone
- **GIVEN** a ModuleInstance with detected drift, unchanged digests and one rendered object missing
- **WHEN** the controller completes Phase 5 (Apply)
- **THEN** only the missing object was applied
- **AND** `Drifted=True` condition remains set

### Requirement: Drift condition cleared after apply
When apply runs (due to source, config or render changes, or to update the managed-by label), the controller SHALL clear the `Drifted` condition, since the apply resolves the drift.

#### Scenario: Apply clears drift condition
- **GIVEN** a ModuleRelease with `Drifted=True` and new source changes triggering apply
- **WHEN** Phase 5 (Apply) completes successfully
- **THEN** the `Drifted` condition is removed or set to `False`
