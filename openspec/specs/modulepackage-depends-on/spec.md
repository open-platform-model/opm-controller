## Purpose

Defines ordering semantics for Release CRs: how `spec.dependsOn` blocks reconciliation until referenced Releases are `Ready=True`, and the namespace scope of those references.

## Requirements

### Requirement: DependsOn ordering
The ModulePackage reconciler MUST check `spec.dependsOn` before any other work. If a package that is referenced with `waitFor: Ready`, or without `waitFor`, is not `Ready=True`, the reconciler MUST requeue without proceeding. What `waitFor: Healthy` does stands in its own requirements.

#### Scenario: All dependencies ready
- **WHEN** a ModulePackage has `spec.dependsOn` listing other ModulePackages without `waitFor`, and all of them have `Ready=True`
- **THEN** the reconciler proceeds with normal reconciliation, whether they are healthy or not

#### Scenario: Dependency not ready
- **WHEN** a ModulePackage has `spec.dependsOn` listing one without `waitFor` that does not have `Ready=True`
- **THEN** the reconciler sets `Ready=False` with reason `DependenciesNotReady`, emits an event naming the blocking dependency, and requeues with interval

#### Scenario: Dependency not found
- **WHEN** a ModulePackage has `spec.dependsOn` referencing one without `waitFor` that does not exist
- **THEN** the reconciler sets `Ready=False` with reason `DependenciesNotReady` and requeues with interval

#### Scenario: No dependencies
- **WHEN** a ModulePackage has no `spec.dependsOn` entries (empty or nil)
- **THEN** the reconciler proceeds with normal reconciliation without dependency checks

### Requirement: DependsOn references same-namespace Releases
The `spec.dependsOn` field MUST reference Release CRs in the same namespace as the Release CR itself. Cross-namespace dependencies are not supported.

#### Scenario: Same-namespace dependency
- **WHEN** `spec.dependsOn` references a Release by name without a namespace
- **THEN** the reconciler looks up the dependency in the same namespace as the Release CR

#### Scenario: Cross-namespace dependency specified
- **WHEN** `spec.dependsOn` references a Release with a namespace different from the Release CR
- **THEN** the reconciler sets `Ready=False` with reason `DependenciesNotReady` and a message indicating cross-namespace dependencies are not supported

### Requirement: A ready dependency wakes its dependents
When a ModulePackage turns `Ready=True`, or turns healthy as `waitFor: Healthy` asks it, the controller MUST reconcile the ModulePackages of its namespace that list it in `spec.dependsOn`, without waiting for their interval.

#### Scenario: The dependency turns Ready
- **WHEN** a ModulePackage waits with `DependenciesNotReady` and its dependency turns `Ready=True`
- **THEN** the waiting ModulePackage is reconciled at once

#### Scenario: The dependency turns healthy
- **WHEN** a ModulePackage waits with `DependencyNotHealthy` and its dependency turns `Healthy=True`
- **THEN** the waiting ModulePackage is reconciled at once

### Requirement: A dependency says what is waited for
An entry of `spec.dependsOn` SHALL take an optional `waitFor` with the values `Ready` and `Healthy`. Without it the entry means `Ready`. An entry with `Healthy` is met when the referenced package has `Ready=True` and `Healthy=True`, the controller has observed its present generation, and no new version of it waits for another package. One package MAY wait for several others in different ways.

#### Scenario: Another value
- **WHEN** `waitFor` is set to `Running`
- **THEN** the API server refuses the ModulePackage

#### Scenario: A chain of packages
- **GIVEN** a shop that waits for a middle package, which waits for a database that is not healthy, all installed
- **WHEN** the middle package and the shop both get a new version
- **THEN** the new version of the shop is not applied before the one of the middle package is applied and healthy

#### Scenario: Ready and not healthy
- **WHEN** the referenced package is `Ready=True` and `Healthy=False`
- **THEN** an entry with `waitFor: Healthy` is not met, and one without `waitFor` is

#### Scenario: One entry of each kind is not met
- **WHEN** one entry waits for `Ready`, another one for `Healthy`, and neither is met
- **THEN** the ModulePackage reports `DependenciesNotReady` and names the first one

#### Scenario: Another namespace
- **WHEN** an entry with `waitFor: Healthy` names a package of another namespace
- **THEN** it is refused with `DependenciesNotReady`, as an entry without `waitFor` is

### Requirement: Healthy means the version that the source serves now
An entry with `waitFor: Healthy` is not met while the source of the referenced package is `Ready` and serves an artifact that this package has not applied. The message SHALL say so. When the referenced package records that artifact and is healthy, its dependents MUST be reconciled at once, also when `Healthy` did not change.

#### Scenario: One commit changes both
- **GIVEN** a database and a shop that waits for it with `waitFor: Healthy`, both healthy
- **WHEN** both get a new artifact at the same moment
- **THEN** the shop keeps its version until the database has applied its new artifact and is healthy with it

#### Scenario: Two versions that came during a suspension
- **GIVEN** both packages in a namespace that `opmodel.dev/suspend` suspends, and a new artifact for each
- **WHEN** the annotation is taken off
- **THEN** the shop keeps its version until the database has applied its new artifact and is healthy with it

#### Scenario: The new artifact changes no object
- **WHEN** the new artifact of the database renders the same objects
- **THEN** the shop goes on as soon as the database has recorded it

### Requirement: A package is installed when the other one is healthy
While an entry with `waitFor: Healthy` is not met, a ModulePackage that was never applied MUST NOT be rendered or applied. It SHALL have `Reconciling=True` and `Ready=Unknown`, both with the reason `DependencyNotHealthy` and a message that names the package it waits for.

#### Scenario: The first install
- **GIVEN** a shop that depends on a database with `waitFor: Healthy`
- **WHEN** the database is `Ready=True` and not healthy
- **THEN** no object of the shop exists, and its conditions name the database
- **AND** the shop is installed without any further action when the database is healthy

### Requirement: Only a new version waits
While an entry with `waitFor: Healthy` is not met, a ModulePackage that was applied SHALL go on being reconciled as long as its source and its render give what was applied. When they give something else, that version MUST NOT be applied: `Reconciling` SHALL be `True` with the reason `DependencyNotHealthy` and name the package it waits for, and `Ready` SHALL keep its value. The version SHALL be applied when the entry is met. An apply of a version that began before SHALL go on.

#### Scenario: A crash later
- **GIVEN** an installed shop that depends on a database with `waitFor: Healthy`
- **WHEN** the database turns not healthy and nothing of the shop changed
- **THEN** the shop stays `Ready=True` without `Reconciling`

#### Scenario: A new version during the crash
- **WHEN** the source of the shop then serves a new artifact
- **THEN** the objects of the shop stay as they are, `Ready` stays `True`, and `Reconciling` is `True` with `DependencyNotHealthy`
- **AND** the new version is applied when the database is healthy again, and `Reconciling` is gone

#### Scenario: The new version is taken back
- **WHEN** the source serves the applied artifact again before the database is healthy
- **THEN** `Reconciling` is gone

#### Scenario: An apply that failed halfway
- **GIVEN** a new version of the shop of which an apply failed
- **WHEN** the database turns not healthy and the apply is tried again
- **THEN** the version is applied

### Requirement: Healthy speaks of the applied version while a new one waits
While a new version of a ModulePackage waits, `Healthy` SHALL go on being judged for the applied version and SHALL keep the generation that it was judged for, so that a wait for the present generation does not end.

#### Scenario: A changed spec waits
- **GIVEN** a healthy package whose spec changed, and a new version of it that waits
- **WHEN** the controller judges its health
- **THEN** `Healthy` is `True` with the generation from before the change
