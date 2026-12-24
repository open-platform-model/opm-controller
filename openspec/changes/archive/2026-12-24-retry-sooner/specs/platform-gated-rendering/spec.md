## ADDED Requirements

### Requirement: The first platform build wakes what waits for it
When a platform package is stored while none was held, the controller SHALL reconcile every ModuleInstance and ModulePackage whose `Ready` reason is `PlatformNotReady`, and no other. A render that found no platform while one is held by the end of the attempt SHALL be retried after the shortest backoff.

#### Scenario: A restart
- **WHEN** the controller starts, the instances report `PlatformNotReady`, and the Platform is then built
- **THEN** they are reconciled without waiting for their backoff
