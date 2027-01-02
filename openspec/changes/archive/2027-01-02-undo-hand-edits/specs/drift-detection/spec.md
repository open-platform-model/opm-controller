## MODIFIED Requirements

### Requirement: Drift detection is informational only
Drift detection MUST NOT trigger a correction unless `spec.rollout.driftCorrection` is `Undo` (`drift-correction`). Creating a rendered object that does not exist ("A missing object is restored") is not a correction of drift: it never applies an object that exists. One label difference is corrected with every setting: a managed-by label that names another OPM runtime on the instance's own object (`module-instance-ownership`). Every other difference of that label is drift.

#### Scenario: Drifted resources are not re-applied
- **GIVEN** a ModuleRelease with detected drift and unchanged digests (no-op)
- **AND** `spec.rollout.driftCorrection` is absent or `None`
- **AND** no restorable rendered object is missing from the cluster
- **AND** no object of the inventory needs an update of its managed-by label
- **WHEN** the controller completes Phase 4
- **THEN** Phase 5 (Apply) is skipped (no-op behavior preserved)
- **AND** `Drifted=True` condition remains set
- **AND** `Ready=True` is preserved (drift is not a failure)

#### Scenario: A restore leaves drifted resources alone
- **GIVEN** a ModuleInstance with detected drift, unchanged digests and one rendered object missing
- **AND** `spec.rollout.driftCorrection` is absent or `None`
- **WHEN** the controller completes Phase 5 (Apply)
- **THEN** only the missing object was applied
- **AND** `Drifted=True` condition remains set

### Requirement: Drift detection runs on every reconcile that renders
Drift detection MUST run on every reconcile that renders, even when digest comparison indicates no-op.

#### Scenario: Drift detected during no-op
- **GIVEN** a ModuleRelease where source, config, and render digests are unchanged
- **AND** `spec.rollout.driftCorrection` is absent or `None`
- **AND** a resource has been manually modified on the cluster
- **AND** the reconcile renders (an input changed or the drift render interval passed)
- **WHEN** the controller reconciles
- **THEN** drift is detected and `Drifted=True` is set
- **AND** apply is still skipped (no source/config/render changes)

### Requirement: A reconcile that skips its render runs no drift detection and drift runs at most once per interval
A reconcile that skips its render (`render-input-key`) MUST NOT run drift detection, and leaves the `Drifted` condition and the drift counter as they were, except for a ModuleInstance with `spec.rollout.driftCorrection: Undo` (`drift-correction`).
The drift render interval (`--drift-render-interval`) bounds how long such skips last, so drift detection runs at most once per interval while the inputs do not change, on the first reconcile after it.

#### Scenario: A skipped render runs no drift detection
- **GIVEN** a Ready ModuleInstance without `Undo` whose inputs are unchanged and whose last confirming render is younger than the drift render interval
- **AND** a resource has been manually modified on the cluster
- **WHEN** the controller reconciles
- **THEN** no dry-run is sent and the `Drifted` condition is unchanged

#### Scenario: Drift is found once the interval has passed
- **GIVEN** the same instance, reconciled again after the drift render interval
- **WHEN** the controller reconciles
- **THEN** it renders, drift is detected and `Drifted=True` is set

## ADDED Requirements

### Requirement: The drift message names field and program
The message of `Drifted=True` SHALL name, beside each object, the fields whose value differs from the render, in the form in which Kubernetes prints a field in a conflict, and for each the program that changed it where Kubernetes records one. It MUST NOT contain a value: an entry of a list without keys is named `[an entry]`. An object whose differing field cannot be told SHALL be named alone.

#### Scenario: A scaled Deployment
- **GIVEN** a ModuleInstance whose Deployment was scaled with `kubectl scale`
- **WHEN** drift detection runs
- **THEN** the message names the Deployment, `.spec.replicas` and `kubectl`

#### Scenario: An image in a container
- **WHEN** the image of the container `web` was changed with `kubectl edit`
- **THEN** the message names `.spec.template.spec.containers[name="web"].image` and `kubectl-edit`

#### Scenario: A Secret
- **WHEN** the value of a key of a Secret was changed
- **THEN** the message names the key and no value

#### Scenario: An entry of a list without keys
- **WHEN** an entry was added with `kubectl edit` to the list `.spec.tokens` with `x-kubernetes-list-type: set`
- **THEN** the message names `.spec.tokens[an entry]` and `kubectl-edit`, and not the entry itself
- **AND** no event, error or log line of the controller shows the entry
