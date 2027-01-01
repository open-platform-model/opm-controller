## MODIFIED Requirements

### Requirement: A change of the annotation takes effect at once
The controller MUST watch Namespaces and reconcile the instances of a namespace when the meaning of its `opmodel.dev/suspend` or `opmodel.dev/prune` annotation changes. Any other change of a Namespace MUST NOT enqueue an instance, and neither MUST its creation or deletion. The controller MUST NOT enqueue an instance with `spec.owner: cli`.

#### Scenario: The annotation is set
- **GIVEN** a Ready instance that waits for its periodic reconcile
- **WHEN** `opmodel.dev/suspend: "true"` is set on its namespace
- **THEN** the instance reports `Suspended` without waiting for that reconcile

#### Scenario: The annotation is removed
- **GIVEN** an instance suspended only by the annotation, whose version changed meanwhile
- **WHEN** the annotation is removed or set to `"false"`
- **THEN** the instance is reconciled and the new version is applied

#### Scenario: An instance with its own suspend stays suspended
- **GIVEN** an instance with `spec.suspend: true` in a suspended namespace
- **WHEN** the annotation is removed
- **THEN** the instance stays suspended, and its message no longer names the namespace

#### Scenario: An unrelated change of the namespace
- **WHEN** a label or another annotation of the namespace changes
- **THEN** no instance is enqueued
