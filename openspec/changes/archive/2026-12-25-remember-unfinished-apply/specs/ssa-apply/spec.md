## ADDED Requirements

### Requirement: An entry of an unfinished apply proves nothing by itself
While `status.applyStartedAt` is set, the apply verdict MUST be asked for a live object that no OPM runtime manages as for an object outside the inventory.

#### Scenario: A foreign object takes a name of an unfinished apply
- **GIVEN** an unfinished apply whose inventory names a ConfigMap, and a ConfigMap of that name that someone else created
- **WHEN** the controller reconciles
- **THEN** it refuses the reconcile with `ApplyRefused` and does not write the ConfigMap
