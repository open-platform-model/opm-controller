## MODIFIED Requirements

### Requirement: The wiring check fails on notify job values
`.tasks/cascade/wiring-check.sh` SHALL fail when: the `notify-downstream` job's `needs`, `if` or `tag` input differs from the values in `.tasks/cascade/wiring-check.yaml`, or its `timeout-minutes` from 20.
(Requirement: The wiring check fails on publish job values and the release env)

#### Scenario: The wiring check fails on a notify job value off the contract
- **WHEN** the `needs`, `if` or `tag` input of the `notify-downstream` job differs from the values in `.tasks/cascade/wiring-check.yaml`, or its `timeout-minutes` from 20
- **THEN** the step "Verify the cascade wiring" fails
