## MODIFIED Requirements

### Requirement: Drift counter tracks detection failures
The `drift` counter MUST be incremented when the drift detection API call fails and reset when it succeeds. A dry run that is refused for a list entry of another program is drift and no failure (`drift-detection`).

#### Scenario: Drift detection failure increments drift counter
- **GIVEN** a ModuleRelease with `status.failureCounters.drift=0`
- **WHEN** Phase 4 drift detection dry-run fails
- **THEN** `status.failureCounters.drift` becomes 1
