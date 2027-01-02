## ADDED Requirements

### Requirement: A claim that was made larger is no drift
When the live size request of a PersistentVolumeClaim is larger than the rendered one, the comparison SHALL take the live one as rendered, with every setting of `driftCorrection`. The controller MUST NOT ask for a smaller size when it puts other values of the claim back. With `Undo`, what was added to a claim by hand is neither removed nor reported.

#### Scenario: A claim grown by hand
- **GIVEN** a claim with 1Gi in the render whose request was raised to 2Gi
- **WHEN** drift detection runs
- **THEN** it does not fail, and `Drifted` does not name the claim

#### Scenario: A label of a grown claim
- **GIVEN** the same claim on an instance with `Undo`
- **WHEN** a label that the module sets is changed on it
- **THEN** the label goes back and the request stays 2Gi

### Requirement: One object that cannot be compared does not hide the others
When the dry run of one object fails, drift detection SHALL go on with the other objects, and `Drifted` SHALL be `True` and name those that differ. The failure SHALL still count in `status.failureCounters.drift`. When no other object differs, the condition is as the failure leaves it ("Drift detection failure increments counter").

#### Scenario: A refused object beside an edited one
- **GIVEN** an instance without `Undo` with two ConfigMaps, where the API server refuses the dry run of the first
- **WHEN** the second was edited and the instance renders
- **THEN** `Drifted` is `True` and names the second
- **AND** `status.failureCounters.drift` is incremented
