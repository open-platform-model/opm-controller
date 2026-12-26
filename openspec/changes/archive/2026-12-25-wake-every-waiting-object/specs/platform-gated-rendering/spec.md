## MODIFIED Requirements

### Requirement: The first platform build wakes what waits for it
When a platform package is stored while none was held, the controller SHALL reconcile every ModuleInstance and ModulePackage whose render found no platform, and every one whose `Ready` reason is `PlatformNotReady`, and no other. This SHALL hold also for an object whose `PlatformNotReady` mark is written, or reaches the controller's cache, after the package was stored. A render that found no platform while one is held by the end of the attempt SHALL be retried after the shortest backoff.

#### Scenario: A restart
- **WHEN** the controller starts, the instances report `PlatformNotReady`, and the Platform is then built
- **THEN** they are reconciled without waiting for their backoff

#### Scenario: The mark is written after the build
- **WHEN** a render found no platform, and the platform is built before the object's `PlatformNotReady` mark is written
- **THEN** the object is reconciled again without waiting for its backoff
