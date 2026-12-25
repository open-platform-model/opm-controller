## ADDED Requirements

### Requirement: A ready dependency wakes its dependents
When a ModulePackage turns `Ready=True`, the controller MUST reconcile the ModulePackages of its namespace that list it in `spec.dependsOn`, without waiting for their interval.

#### Scenario: The dependency turns Ready
- **WHEN** a ModulePackage waits with `DependenciesNotReady` and its dependency turns `Ready=True`
- **THEN** the waiting ModulePackage is reconciled at once
