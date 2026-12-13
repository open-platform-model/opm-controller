## MODIFIED Requirements

### Requirement: The controller carries no core-pin constant of its own
The controller SHALL carry no core-pin constant of its own.

#### Scenario: Core pin follows the library

- **WHEN** the controller is built against a library release whose default schema module names core `v1.2.0`
- **THEN** the generated `cue.mod` pins `opmodel.dev/core@v1` at `v1.2.0` with no controller-side constant involved, and a later library bump changes the pin without a controller code change
