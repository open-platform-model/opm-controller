## MODIFIED Requirements

### Requirement: The install page says what a catalog on another core major shows

The install page SHALL say what a build of the opm catalog on another core major than the controller shows: the Platform reports `READY` `False` with the reason `CoreMajorMismatch`, its message names the catalog and both core majors, and a running controller keeps the last good platform in use. It SHALL say what an instance reports after a restart of the controller. It SHALL NOT say that such a build gives `Generated`, `RenderFailed` or `BuildFailed`.

#### Scenario: A catalog on another core major

- **WHEN** a reader reads the step that creates the Platform
- **THEN** it names `CoreMajorMismatch` for a build of the catalog on another core major, and no sentence says that such a build gives `Generated`, `RenderFailed` or `BuildFailed`

#### Scenario: A restart of the controller after a core major refusal

- **WHEN** a reader reads what the step says of a restart of the controller
- **THEN** it says that no platform is held until the Platform builds again, and that an instance reports `PlatformNotReady` when its inputs change or once `--drift-render-interval` has passed, and no sentence says that an unchanged instance keeps its last render with no bound in time
