## ADDED Requirements

### Requirement: An object with a list entry of another program in the way is drift
When the API server refuses the dry run of an object because another program holds a list entry, or a field in one, that the render does not have, the controller MUST count that object as drifted, whichever program it is. It MUST go on with the other objects. It MUST NOT change the object or the ownership of its fields.

#### Scenario: A port changed with kubectl
- **GIVEN** a Ready ModuleInstance whose Deployment has the port 80 with the name `http`, changed to 8080 with `kubectl edit`
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** `Drifted` is `True` with reason `DriftDetected`, and the message names the Deployment
- **AND** the port is still 8080, `Ready` is `True` and `status.failureCounters.drift` is not incremented

#### Scenario: Another program
- **WHEN** `some-ui` changed the port in place of `kubectl`
- **THEN** `Drifted` is `True` with reason `DriftDetected`

#### Scenario: A fixed node port
- **WHEN** the port of a Service with a fixed node port was changed with `kubectl`, and the API server answers with an internal error
- **THEN** `Drifted` is `True`, and the message names the Service

#### Scenario: Another object that drifted
- **WHEN** a ConfigMap of the same app was changed by hand too
- **THEN** the message names both objects

#### Scenario: A deleted object of the same app
- **WHEN** a ConfigMap of the same app was deleted
- **THEN** the ConfigMap exists again, and the port is still 8080
- **AND** `Drifted` is `True`

## MODIFIED Requirements

### Requirement: Drift detection failure increments counter
If the SSA dry-run API call fails, or drift detection cannot run because the effective ServiceAccount cannot be impersonated, the controller MUST increment `status.failureCounters.drift`. A failure leaves the `Drifted` condition as it was, except that a `Forbidden` answer or a failed impersonation sets it to `Unknown`. A refusal for a list entry of another program is drift and no failure ("An object with a list entry of another program in the way is drift").

#### Scenario: Dry-run API failure
- **GIVEN** a ModuleRelease where the API server returns an error other than `Forbidden` during dry-run
- **AND** the error is not about a list entry of another program
- **WHEN** the controller runs Phase 4
- **THEN** `status.failureCounters.drift` is incremented
- **AND** the `Drifted` condition keeps its previous value
- **AND** the reconcile continues to Phase 5 (drift failure is non-blocking)

#### Scenario: Dry-run refused
- **GIVEN** a ModuleInstance where the API server answers `Forbidden` to the dry-run
- **WHEN** the controller runs Phase 4
- **THEN** `status.failureCounters.drift` is incremented
- **AND** `Drifted` is `Unknown` with reason `DriftCheckForbidden`
- **AND** the reconcile continues (drift failure is non-blocking)

### Requirement: The read the verdict needs is the one read per object before the dry-run
As in requirement "An object adopted by another instance is neither drift nor restored": The read the verdict needs MUST be the one read made per object before the dry-run, so a reconcile that renders sends no more requests per object than before. Only an object whose dry run is refused is read once more after it.
**Source**: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: One read per object
- **GIVEN** a ModuleInstance with ten rendered objects and unchanged digests
- **WHEN** a reconcile renders
- **THEN** the controller sends one GET of its own per object before the dry-run, as before this requirement
