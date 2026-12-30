## ADDED Requirements

### Requirement: The plan of an apply names the keep marks with a wrong value
The check before the first write MUST return every object of the apply list whose `opmodel.dev/keep` value after the apply is neither `true` nor `false`, with the value as written. That MUST include a Job that the apply leaves as it is. The library MUST decide which value is allowed. The check MUST send no further request for it.

#### Scenario: A Job that is left as it is
- **GIVEN** a finished Job marked with the value `ture` whose task did not change and whose update the API server refuses
- **WHEN** the check runs
- **THEN** the plan does not apply the Job and names its mark
