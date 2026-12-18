## MODIFIED Requirements

### Requirement: The install page says what a catalog on another core major shows

The install page SHALL say what a build of the opm catalog on another core major than the controller shows: the Platform reports `READY` `False` with the reason `CoreMajorMismatch`, its message names the catalog and both core majors, and a running controller keeps the last good platform in use; after a restart of the controller no platform is held, and each instance reports `PlatformNotReady`. It SHALL NOT say that such a build gives `Generated`, `RenderFailed` or `BuildFailed`.

#### Scenario: A catalog on another core major

- **WHEN** a reader reads the step that creates the Platform
- **THEN** it names `CoreMajorMismatch` for a build of the catalog on another core major, and no sentence says that such a build gives `Generated`, `RenderFailed` or `BuildFailed`
