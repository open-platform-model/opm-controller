## MODIFIED Requirements

### Requirement: The existing reason constants stay defined
The status package SHALL define the reason constants used on the Ready condition beside the existing `ResolutionFailed`, `RenderFailed`, `PlatformNotReady` and the Platform reasons `Generated`, `BuildFailed`, `CoreMajorMismatch`, `GenerateFailed`.

#### Scenario: Reason constants available
- **WHEN** code imports `internal/status`
- **THEN** all reason constants are available as exported string constants
