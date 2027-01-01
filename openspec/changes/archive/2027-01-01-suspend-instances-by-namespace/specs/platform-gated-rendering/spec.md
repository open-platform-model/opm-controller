## MODIFIED Requirements

### Requirement: A Platform event enqueues only the controller-managed, unsuspended ModuleInstances
As in requirement "Fields that re-enqueue": Platform create and delete events SHALL re-enqueue. The reconciler SHALL enqueue only the controller-managed ModuleInstances (`spec.owner` absent, empty or `controller`) that are not suspended, by `spec.suspend` or by the annotation `opmodel.dev/suspend` on their namespace. Their own watch, or the watch of the namespace, reconciles the others when that changes. When the namespace cannot be read, the instance SHALL be enqueued.

#### Scenario: CLI-owned and suspended instances are not enqueued

- **GIVEN** one `ModuleInstance` with `spec.owner: cli`, one with `spec.suspend: true` and one controller-managed instance
- **WHEN** the Platform's `Ready` condition moves to `True` with reason `Generated`
- **THEN** only the controller-managed instance is enqueued

#### Scenario: Instances of a suspended namespace are not enqueued

- **GIVEN** one controller-managed instance in a namespace with `opmodel.dev/suspend: "true"` and one in a namespace without it
- **WHEN** the Platform's `Ready` condition moves to `True` with reason `Generated`
- **THEN** only the instance in the second namespace is enqueued
