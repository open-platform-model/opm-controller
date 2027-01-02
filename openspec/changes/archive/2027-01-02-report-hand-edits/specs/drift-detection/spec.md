## MODIFIED Requirements

### Requirement: A reconcile that skips its render runs no drift detection and drift runs at most once per interval
A reconcile that skips its render (`render-input-key`) MUST NOT run drift detection, and leaves the `Drifted` condition and the drift counter as they were, except for a ModuleInstance with `spec.rollout.driftCorrection: Report` or `Undo` (`drift-correction`).
The drift render interval (`--drift-render-interval`) bounds how long such skips last, so drift detection runs at most once per interval while the inputs do not change, on the first reconcile after it.

#### Scenario: A skipped render runs no drift detection
- **GIVEN** a Ready ModuleInstance without `Report` or `Undo` whose inputs are unchanged and whose last confirming render is younger than the drift render interval
- **AND** a resource has been manually modified on the cluster
- **WHEN** the controller reconciles
- **THEN** no dry-run is sent and the `Drifted` condition is unchanged

#### Scenario: Drift is found once the interval has passed
- **GIVEN** the same instance, reconciled again after the drift render interval
- **WHEN** the controller reconciles
- **THEN** it renders, drift is detected and `Drifted=True` is set

### Requirement: Drift condition cleared after apply
When apply runs (due to source, config or render changes, or to update the managed-by label), the controller SHALL clear the `Drifted` condition, since the apply resolves the drift. With `spec.rollout.driftCorrection: Report` or `Undo` on a ModuleInstance it SHALL set the condition to `False` instead (`drift-correction`).

#### Scenario: Apply clears drift condition
- **GIVEN** a ModuleRelease with `Drifted=True` and new source changes triggering apply
- **WHEN** Phase 5 (Apply) completes successfully
- **THEN** the `Drifted` condition is removed or set to `False`

### Requirement: A later drift detection replaces the condition and a successful apply removes it
As in requirements "A Forbidden read or dry-run sets Drifted to Unknown" and "A ServiceAccount that cannot be impersonated sets Drifted to Unknown": A later drift detection that succeeds SHALL replace the condition with its verdict, and a successful apply of the rendered set SHALL remove it, or set it to `False` ("Drift condition cleared after apply").

#### Scenario: The refusal ends

- **GIVEN** the same instance after `deploy-sa` was given the `patch` verb again
- **WHEN** the controller reconciles and renders
- **THEN** the `Drifted` condition carries the verdict of the dry-run: removed when nothing drifted, `True` when an object did
- **AND** `status.failureCounters.drift` is zero
