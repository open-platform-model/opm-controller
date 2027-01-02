## ADDED Requirements

### Requirement: Edits are undone while a new version waits
While a new version of a ModulePackage waits for a package to be healthy (`modulepackage-depends-on`), the controller SHALL go on with `Undo` and `Report` against the last applied render, as far as it holds that render, and create a deleted object again with `Undo`. It MUST NOT write a value of the version that waits. When it does not hold that render, `Drifted` SHALL be `Unknown` with the reason `DependencyNotHealthy`.

#### Scenario: An edit during the wait
- **GIVEN** a package with `Undo` that depends on one with `waitFor: Healthy`, which is not healthy, and a new artifact that waits
- **WHEN** a Deployment of the package is scaled by hand
- **THEN** the count of the applied version is back within seconds
- **AND** no object carries a value of the new version

#### Scenario: A deleted object during the wait
- **GIVEN** the same package
- **WHEN** its Service is deleted
- **THEN** it exists again within seconds, as in the applied version

#### Scenario: The controller starts during the wait
- **WHEN** the controller starts while the new version waits, and a Deployment of the package is scaled by hand
- **THEN** the count stays, and `Drifted` is `Unknown` with `DependencyNotHealthy`
- **AND** the edit is gone when the new version is applied
