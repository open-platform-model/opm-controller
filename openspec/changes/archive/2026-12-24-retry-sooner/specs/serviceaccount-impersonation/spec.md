## ADDED Requirements

### Requirement: An instance whose ServiceAccount does not exist is not Ready
When the API server answers NotFound for the effective ServiceAccount of a ModuleInstance or ModulePackage that is not being deleted, the reconcile SHALL report `Ready=False` with reason `ImpersonationFailed`, also with unchanged digests and where the render would be skipped. A read that fails for another cause SHALL NOT change `Ready` of a reconcile with unchanged digests.

#### Scenario: The ServiceAccount is deleted
- **WHEN** the ServiceAccount of a Ready instance is deleted and the instance is reconciled
- **THEN** it is `Ready=False` with reason `ImpersonationFailed`, and it recovers when the ServiceAccount returns

#### Scenario: The API server does not answer
- **WHEN** the read of the ServiceAccount fails with a server error and nothing changed
- **THEN** the instance stays `Ready`
