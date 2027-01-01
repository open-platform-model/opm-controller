## ADDED Requirements

### Requirement: The Suspended event is sent once for each cause
The controller MUST emit the `Suspended` event when a ModuleInstance becomes suspended and when what suspends it changes, with the message of the `Ready` condition. A reconcile that finds the instance suspended for the same cause MUST NOT emit it again.

#### Scenario: Reconciled twice while suspended
- **WHEN** a suspended instance is reconciled again and its cause is the same
- **THEN** no second `Suspended` event is emitted

#### Scenario: The cause changes
- **GIVEN** an instance suspended by the annotation of its namespace
- **WHEN** `spec.suspend` is set to `true` too
- **THEN** a `Suspended` event with the new message is emitted

### Requirement: A wrong value of a namespace annotation is reported by a warning
When the value of `opmodel.dev/suspend` on the namespace of a ModuleInstance is not allowed, the controller MUST emit a `Warning` event with reason `InvalidNamespaceMark` and action `Suspend` on the instance, which names the annotation, the value and the namespace. It MUST be emitted once for each wrong value.

#### Scenario: A typing error
- **WHEN** the annotation of namespace `shop` is set to `ture`
- **THEN** each instance the controller reconciles in it gets one `InvalidNamespaceMark` event that names `opmodel.dev/suspend`, `ture` and `shop`

#### Scenario: Another wrong value
- **WHEN** the value changes from `ture` to `yes`
- **THEN** one more event names `yes`

#### Scenario: Reconciled again
- **WHEN** the instance is reconciled again with the same wrong value
- **THEN** no further event is emitted
