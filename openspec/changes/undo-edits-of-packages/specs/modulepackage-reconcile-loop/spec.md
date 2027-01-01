## MODIFIED Requirements

### Requirement: A ModulePackage restores missing objects
A reconcile of a ModulePackage with unchanged digests MUST create the rendered objects that do not exist, except a Job with `ttlSecondsAfterFinished` or without a task record, and with `Report` or `Undo` a Job that had finished, and MUST NOT write an object that exists, unless `spec.rollout.driftCorrection: Undo` puts an edit of it back (`drift-correction`).

#### Scenario: A deleted object comes back
- **GIVEN** a Ready ModulePackage with an unchanged source
- **WHEN** an applied ConfigMap is deleted and the package is reconciled
- **THEN** the ConfigMap exists again

## ADDED Requirements

### Requirement: A missing object of a package asks for a render
A reconcile of a ModulePackage without `Report` or `Undo` whose inventory names an object that does not exist MUST NOT skip its render. With one of them `drift-correction` SHALL say when the object is created again.

#### Scenario: A deleted object and a recent render
- **GIVEN** a Ready ModulePackage without the setting that would skip its next render
- **WHEN** an applied ConfigMap is deleted and the package is reconciled
- **THEN** it renders, and the ConfigMap exists again
