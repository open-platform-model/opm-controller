## MODIFIED Requirements

### Requirement: A refused or unidentified drift check counts as failed and restores nothing
As in requirements "A Forbidden read or dry-run sets Drifted to Unknown" and "A ServiceAccount that cannot be impersonated sets Drifted to Unknown": Both cases SHALL count as a failed drift detection, SHALL leave the missing set unknown so that nothing is restored, and SHALL NOT change `Ready` or the outcome of a reconcile with unchanged digests, except for a ServiceAccount that does not exist and for an app that was not taken over (`module-instance-ownership`).

#### Scenario: A refused drift check restores nothing
- **WHEN** the dry-run or the read is refused as `Forbidden` on an app that the controller runs
- **THEN** the missing set is unknown, nothing is restored, and the `Ready` condition and the outcome of a reconcile with unchanged digests do not change
#### Scenario: One read per object
- **GIVEN** a ModuleInstance with ten rendered objects and unchanged digests
- **WHEN** a reconcile renders
- **THEN** the controller sends one GET of its own per object before the dry-run, as before this requirement
