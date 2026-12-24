## MODIFIED Requirements

### Requirement: Every other failure stalls and requeues on the 30-minute recheck
As in requirement "Registry fetch failures are transient wherever they occur": Every other failure SHALL set `Ready=False` and `Stalled=True` and produce `FailedStalled`, requeued on the 30-minute recheck. Its reason follows the typed cause; a failure during module acquisition or package load that carries no other typed cause is `ResolutionFailed`. The status message SHALL be the error's message as the renderer words it, followed by what the Platform has to do with it.

#### Scenario: A failure that is not transient stalls
- **WHEN** a failure is not transient
- **THEN** `Ready=False` and `Stalled=True` are set, the outcome is `FailedStalled` and the object is requeued on the 30-minute recheck
