## MODIFIED Requirements

### Requirement: Deletion with prune disabled orphans resources
When a ModuleRelease with `spec.prune=false` is deleted, the controller MUST remove the finalizer without deleting any resources, unless it is a provider in use (capability `registration-removal-guard`), which keeps the finalizer.

#### Scenario: Orphan resources when prune is false
- **GIVEN** a ModuleRelease with `spec.prune=false` and a non-zero `DeletionTimestamp`
- **WHEN** the controller reconciles the resource
- **THEN** no resources are deleted
- **AND** the `releases.opmodel.dev/cleanup` finalizer is removed
- **AND** the ModuleRelease deletion completes
