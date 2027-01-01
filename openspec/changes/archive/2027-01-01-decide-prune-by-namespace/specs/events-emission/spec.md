## ADDED Requirements

### Requirement: A wrong value of the prune annotation is reported by a warning
When the value of `opmodel.dev/prune` on the namespace of a ModuleInstance or a ModulePackage is not allowed, the controller MUST emit a `Warning` event with reason `InvalidNamespaceMark` and action `Prune` on the object, which names the annotation, the value and the namespace, once for each wrong value.

#### Scenario: Both annotations are wrong
- **WHEN** `opmodel.dev/suspend` and `opmodel.dev/prune` both have the value `ture`
- **THEN** the object gets one event for each of the two

#### Scenario: Reconciled again
- **WHEN** the object is reconciled again with the same wrong value
- **THEN** no further event is emitted
