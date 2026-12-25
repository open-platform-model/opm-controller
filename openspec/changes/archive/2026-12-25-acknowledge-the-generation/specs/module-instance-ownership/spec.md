## ADDED Requirements

### Requirement: The acknowledgement says that no apply is under way
The `ManagedExternally` acknowledgement MUST carry, in the `observedGeneration` of the `Ready` condition, the generation of the instance it acknowledges. It MUST be written only by a reconcile that starts after every earlier reconcile of the instance has ended. A client that reads it at a generation at or after its change of `spec.owner` MAY take that no apply of the controller is under way or will start.

#### Scenario: A hand-over during an apply
- **WHEN** `spec.owner` is set to `cli` while the controller applies the instance
- **THEN** `Ready` with reason `ManagedExternally` and the new generation appears only after that apply has ended
