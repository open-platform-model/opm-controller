## ADDED Requirements

### Requirement: A ModuleInstance can hold the versions that were applied

`ModuleInstance` SHALL have an optional list `status.revisions`. An entry SHALL require `revision`, a whole number of at least 1, `module` with a path and a version, `appliedAt` and `renderDigest`. It SHALL allow `values`, `healthyAt`, `restoredFrom`, `catalogs`, `restore` and `packageFields`. The list SHALL be replaced as a whole.

#### Scenario: A list is written and read

- **WHEN** a list with two entries that use every field is written to the status
- **THEN** it reads back as it was written

#### Scenario: Values of any shape

- **WHEN** the values of an entry hold nested objects, lists, an empty object, an empty list, `null` and the whole number 9007199254740993
- **THEN** all of them are there when the entry is read

#### Scenario: An entry without its module

- **WHEN** an entry has no `module`
- **THEN** the API server refuses the write

#### Scenario: An unknown result of the check

- **WHEN** `restore` holds another word than `Exact`, `PackageFields`, `LocalModule` or `TooLarge`
- **THEN** the API server refuses the write

### Requirement: An instance says how many versions are remembered

`ModuleInstance` SHALL have an optional field `spec.revisionHistoryLimit`, a whole number from 0 to 50, with no default in the definition.

#### Scenario: Turned off

- **WHEN** a ModuleInstance is written with `revisionHistoryLimit: 0`
- **THEN** the API server accepts it, and the field reads back as 0 and not as absent

#### Scenario: Out of range

- **WHEN** the value is -1 or 51
- **THEN** the API server refuses the write

#### Scenario: Not set

- **WHEN** a ModuleInstance is written without the field
- **THEN** it has none when it is read

### Requirement: An instance without the fields is as before

The fields SHALL NOT be required, and the controller SHALL reconcile an instance without them as it did before they existed. A status write of the controller SHALL keep a list that somebody else wrote.

#### Scenario: The controller writes the status

- **WHEN** the CLI wrote `status.revisions` and the controller then acknowledges that the CLI looks after the instance
- **THEN** the list is as it was
