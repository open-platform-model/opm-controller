## ADDED Requirements

### Requirement: The events of a suspended namespace are sent for a package
For a ModulePackage the controller MUST emit the `Suspended` event once for each cause and the `InvalidNamespaceMark` event once for each wrong value, as for a ModuleInstance.

#### Scenario: Reconciled twice while suspended
- **WHEN** a suspended package is reconciled again and its cause is the same
- **THEN** no second `Suspended` event is emitted

#### Scenario: A typing error
- **WHEN** the annotation has the value `ture`
- **THEN** the package gets one `InvalidNamespaceMark` event that names the annotation, the value and the namespace
