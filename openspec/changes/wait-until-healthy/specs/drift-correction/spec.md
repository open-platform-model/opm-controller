## ADDED Requirements

### Requirement: Edits are undone while a new version waits
While a new version of a ModulePackage waits for a package to be healthy (`modulepackage-depends-on`), the controller SHALL go on with `Undo` and `Report` against the last applied render, as far as it holds that render, and create a deleted object again with `Undo`. It MUST NOT write a value of the version that waits.

#### Scenario: An edit during the wait
- **GIVEN** a package with `Undo` that depends on one with `waitFor: Healthy`, which is not healthy, and a new artifact that waits
- **WHEN** a Deployment of the package is scaled by hand
- **THEN** the count of the applied version is back within seconds
- **AND** no object carries a value of the new version

#### Scenario: A deleted object during the wait
- **GIVEN** the same package
- **WHEN** its Service is deleted
- **THEN** it exists again within seconds, as in the applied version
