## MODIFIED Requirements

### Requirement: A ModulePackage restores missing objects
A reconcile of a ModulePackage with unchanged digests MUST create the rendered objects that do not exist, except a Job with `ttlSecondsAfterFinished` or without a task record, and MUST NOT write an object that exists, unless `spec.rollout.driftCorrection: Undo` puts an edit of it back (`drift-correction`). A reconcile whose inventory names an object that does not exist MUST NOT skip its render.

#### Scenario: A deleted object comes back
- **GIVEN** a Ready ModulePackage with an unchanged source
- **WHEN** an applied ConfigMap is deleted and the package is reconciled
- **THEN** the ConfigMap exists again
