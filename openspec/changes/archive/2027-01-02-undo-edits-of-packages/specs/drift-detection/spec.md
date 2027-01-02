## ADDED Requirements

### Requirement: A package is compared only with the setting
A ModulePackage SHALL have the condition `Drifted` only with `spec.rollout.driftCorrection: Report` or `Undo`, and the controller MUST NOT compare the objects of any other package. `Ready` of the package SHALL NOT change because something differs or could not be compared.

#### Scenario: Without the setting
- **WHEN** an object of a ModulePackage without the setting is edited and the package renders again
- **THEN** there is no condition `Drifted`, and no dry run is sent for the comparison

#### Scenario: The setting is taken off
- **WHEN** the setting of a package is set to `None`
- **THEN** its condition `Drifted` is gone

#### Scenario: An account that may not write
- **GIVEN** a package with `Undo` whose ServiceAccount lost the right to patch
- **WHEN** it renders with unchanged digests
- **THEN** `Drifted` is `Unknown` with `DriftCheckForbidden`, and `Ready` stays `True`
