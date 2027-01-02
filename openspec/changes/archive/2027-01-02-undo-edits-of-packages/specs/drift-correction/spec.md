## ADDED Requirements

### Requirement: A package gets what an instance gets
Every requirement of this capability about a ModuleInstance SHALL hold for a ModulePackage with the same setting, unless one names a field that only a ModuleInstance has (`spec.owner`). In place of the interval of an instance its `spec.interval` SHALL count, and without it the default of a package, 5 minutes.

#### Scenario: A scaled Deployment and an added label
- **GIVEN** a Ready ModulePackage with `Undo`
- **WHEN** its Deployment is scaled and gets a label with `kubectl`
- **THEN** both are gone within 5 seconds each, and `DriftUndone` events on the package name them
- **AND** no artifact is fetched and nothing is rendered

#### Scenario: Report
- **GIVEN** a Ready ModulePackage with `Report`
- **WHEN** its Deployment is scaled
- **THEN** `Drifted` on the package names `.spec.replicas` and `kubectl`, and the count stays

#### Scenario: A deleted Service with Report
- **WHEN** a Service of a package with `Report` is deleted
- **THEN** `Drifted` names it as deleted, and the next render creates it again, not the edit

#### Scenario: A deleted Service
- **WHEN** a Service of a package with `Undo` is deleted
- **THEN** it exists again within seconds

#### Scenario: A finished Job
- **WHEN** a finished Job of a Healthy package with `Undo` is deleted
- **THEN** it is not run again

#### Scenario: A fight
- **WHEN** another program sets a value of a package with `Undo` again after each undo
- **THEN** the pauses grow, and after the number of tries `Drifted` is `True` with `DriftUndoGivenUp`

#### Scenario: A named field
- **GIVEN** a Deployment of the package whose render names `.spec.replicas` in `opmodel.dev/unmanaged-fields`
- **WHEN** it is scaled and labelled by hand
- **THEN** the count stays, the label goes, and `Drifted` is `InSync` and names the field

#### Scenario: A missing right
- **WHEN** the ServiceAccount of the package may not watch Deployments
- **THEN** `Drifted` is `False` with `WatchForbidden`, and an edit goes back at the next `spec.interval`

### Requirement: An edit of a package is held against the artifact that the source serves
An undo of a ModulePackage SHALL write only values of the render of the artifact that its source serves at that time. The one exception is a new version that waits for a package to be healthy: until it is applied, the last applied render counts.

#### Scenario: A new artifact and an edit
- **GIVEN** a package with `Undo` whose source serves a new artifact
- **WHEN** an object is edited
- **THEN** the new artifact is rendered and applied, and no value of the earlier one is written

### Requirement: A package that does nothing undoes nothing
While a ModulePackage is suspended, by `spec.suspend` or by the annotation on its namespace, is being deleted, has a source that is not Ready or is gone, or waits for a package in `spec.dependsOn` that is not Ready, the controller MUST NOT put an edit back. When that ends the edit SHALL go back without another edit.

#### Scenario: A suspended package
- **WHEN** an object of a suspended package is edited
- **THEN** the edit stays and `Drifted` is not `InSync`
- **AND** it goes back after the package resumes

#### Scenario: A source that is not Ready
- **WHEN** an object is edited while the source of the package is not Ready, and later the source serves the same artifact again
- **THEN** the edit stays until then, and goes back after it

#### Scenario: A package that waits
- **GIVEN** a package with `Undo` that depends on one that is not Ready
- **WHEN** an object is edited, and later the other package is Ready
- **THEN** the edit stays until then, and goes back after it

### Requirement: An instance and a package of the same name do not meet
An edit of an object of a ModulePackage SHALL be put back also when a ModuleInstance of the same name and namespace exists, and the other way round.

#### Scenario: The same name twice
- **GIVEN** a ModuleInstance and a ModulePackage with the same name in one namespace, both with `Undo`, with different objects
- **WHEN** an object of each is edited
- **THEN** both edits go back, and each event is on the owner of the object
