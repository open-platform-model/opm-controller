## ADDED Requirements

### Requirement: The plan of an apply names the keep marks with a wrong value
The check before the first write MUST return every object of the apply list whose `opmodel.dev/keep` value after the apply, or else in the render, is neither `true` nor `false`, with the value as written and whether only the module has it. That MUST include a Job that the apply leaves as it is. The library MUST decide which value is allowed. The check MUST send no further request for it.

#### Scenario: A Job that is left as it is
- **GIVEN** a finished Job marked with the value `ture` whose task did not change and whose update the API server refuses
- **WHEN** the check runs
- **THEN** the plan does not apply the Job and names its mark

#### Scenario: A finished Job that is replaced
- **GIVEN** a finished Job that a user marked with the value `ture`, and a render with a changed task and no mark
- **WHEN** the check runs
- **THEN** the plan replaces the Job and names no mark, because the new Job has none
