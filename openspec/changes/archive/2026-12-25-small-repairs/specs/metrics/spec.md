## ADDED Requirements

### Requirement: The series of a deleted instance are dropped
When a ModuleInstance no longer exists, the controller MUST remove every metric series labelled with its name and namespace.

#### Scenario: An instance is deleted
- **WHEN** a ModuleInstance is deleted
- **THEN** `/metrics` holds no series with its name and namespace
