## ADDED Requirements

### Requirement: The prune result names the keep marks with a wrong value
The prune result MUST name each object that only its mark kept in the cluster and whose `opmodel.dev/keep` value is neither `true` nor `false`, with the value as written. An object that was left for another reason MUST NOT be named there. A prune that fails emits no `InvalidMark` event: its retry judges the same objects again.

#### Scenario: An object of another instance with a wrong value
- **GIVEN** two stale objects with the value `ture`, one the instance's own and one of another instance
- **WHEN** the prune runs
- **THEN** both stay, and the result names the value of the own object only
