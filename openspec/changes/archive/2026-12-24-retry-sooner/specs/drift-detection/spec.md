## MODIFIED Requirements

### Requirement: A ServiceAccount that cannot be impersonated sets Drifted to Unknown
When the effective ServiceAccount cannot be impersonated (it does not exist, or the client cannot be built), drift detection SHALL NOT run and the controller SHALL set `Drifted` to `Unknown` with reason `ImpersonationFailed`.

#### Scenario: The ServiceAccount does not exist

- **GIVEN** a Ready ModuleInstance whose ServiceAccount was deleted
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** no dry-run is sent, by any identity
- **AND** `Drifted` is `Unknown` with reason `ImpersonationFailed`
- **AND** `status.failureCounters.drift` is incremented and `Ready` is `False` with reason `ImpersonationFailed`

### Requirement: A refused or unidentified drift check counts as failed and restores nothing
As in requirements "A Forbidden read or dry-run sets Drifted to Unknown" and "A ServiceAccount that cannot be impersonated sets Drifted to Unknown": Both cases SHALL count as a failed drift detection, SHALL leave the missing set unknown so that nothing is restored, and SHALL NOT change `Ready` or the outcome of a reconcile with unchanged digests, except for a ServiceAccount that does not exist.

#### Scenario: A refused drift check restores nothing
- **WHEN** the dry-run or the read is refused as `Forbidden`
- **THEN** the missing set is unknown, nothing is restored, and the `Ready` condition and the outcome of a reconcile with unchanged digests do not change
