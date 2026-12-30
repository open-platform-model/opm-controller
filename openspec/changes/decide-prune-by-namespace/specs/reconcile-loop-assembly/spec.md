## MODIFIED Requirements

### Requirement: A reconcile that skips its render patches only a changed Healthy condition
A reconcile that skips its render because its inputs are unchanged (`render-input-key`) SHALL NOT be an attempt. It judges health (`instance-health`) and MUST NOT patch anything but a changed `status.prune` (`prune-decision`) and the `Healthy` condition, which it patches only when the judgement changed it: every other condition it read is already final, and nothing else it could record has moved.

#### Scenario: A skipped render patches nothing
- **WHEN** a reconcile skips its render because its inputs are unchanged and
  its `Healthy` judgement and `status.prune` are the ones already on status
- **THEN** no status patch is sent
- **AND** `lastAttemptedAt`, history and `status.lastAppliedInputs.renderedAt`
  keep their values

#### Scenario: A skipped render records a changed health judgement
- **WHEN** a reconcile skips its render and the inventory's Deployment has
  rolled out since the last judgement (`Healthy` was `NotRolledOut`)
- **THEN** the only status change is `Healthy=True` with reason `RolledOut`
- **AND** `observedGeneration`, `lastAttemptedAt`, history and
  `status.lastAppliedInputs.renderedAt` keep their values
