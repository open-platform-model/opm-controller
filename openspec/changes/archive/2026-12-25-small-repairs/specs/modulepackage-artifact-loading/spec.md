## ADDED Requirements

### Requirement: spec.path never leaves the artifact
`spec.path` MUST be resolved against the root of the artifact, so that a `..` element never leads outside it. A folder whose name contains two dots MUST be accepted as any other folder.

#### Scenario: A folder name with two dots
- **WHEN** `spec.path` is `v1..2` and the artifact holds that folder
- **THEN** the package in it is loaded

#### Scenario: A path above the root
- **WHEN** `spec.path` is `../../a`
- **THEN** the folder `a` of the artifact is loaded and nothing outside the artifact is read
