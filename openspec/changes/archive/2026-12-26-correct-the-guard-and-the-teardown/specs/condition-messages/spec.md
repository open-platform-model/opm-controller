## ADDED Requirements

### Requirement: The module path is named only when the controller applied it last
`status.lastAppliedModulePath` MUST be empty when the last apply of the instance was not the controller's: after the instance was acknowledged as `ManagedExternally`, or when `status.lastAppliedRenderDigest` is not that of the newest successful apply in `status.history`. The `IdentityChangeUnsettled` message then names the identities.

#### Scenario: The CLI applied in between
- **WHEN** an instance is handed back by the CLI and a second identity change is refused before the controller applied with success
- **THEN** the message names the identities and no module path to restore
