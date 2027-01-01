## MODIFIED Requirements

### Requirement: A skipped reconcile takes no slot and moves nothing
A skipped reconcile SHALL NOT take a render slot, lease the platform, fetch the source artifact, render, run drift detection, apply, prune or emit an event. It is not a reconcile attempt: it records no outcome, no history and no `lastAttempted*`, and it SHALL NOT move `renderedAt`. A ModuleInstance with `spec.rollout.driftCorrection: Undo` SHALL compare its objects in such a reconcile and put back what differs, with the event that names it, and SHALL patch a changed `Drifted` condition with `Healthy` (`drift-correction`). All else holds for it too.

#### Scenario: A skipped reconcile does nothing beyond health
- **WHEN** a ModuleInstance without `Undo`, or a ModulePackage, skips its render
- **THEN** it does not take a render slot, lease the platform, fetch the source artifact, render, run drift detection, apply, prune or emit an event

#### Scenario: An undo is no attempt
- **WHEN** an edited object of a ModuleInstance with `Undo` is put back without a render
- **THEN** `status.history`, `status.inventory` and the `lastAttempted*` and `lastApplied*` fields keep their values
