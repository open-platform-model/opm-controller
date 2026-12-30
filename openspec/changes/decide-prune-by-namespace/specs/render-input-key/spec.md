## MODIFIED Requirements

### Requirement: A skipped reconcile judges health and patches only the Healthy condition
A skipped reconcile SHALL judge health over `status.inventory` (`instance-health`), and apart from a changed `status.prune` (`prune-decision`) its only status patch SHALL be a changed `Healthy` condition. The `Healthy` condition is the only status that the skip itself writes; it reads the inventory objects and, under impersonation, the ServiceAccount, because a requeue that waits for a rollout must be able to observe it without rendering.

#### Scenario: A skipped instance that has not rolled out requeues

- **WHEN** a Ready ModuleInstance whose recorded key matches its current inputs is `NotRolledOut` and its render is skipped
- **THEN** the renderer is not called, health is judged, and the reconcile requeues after the health requeue
