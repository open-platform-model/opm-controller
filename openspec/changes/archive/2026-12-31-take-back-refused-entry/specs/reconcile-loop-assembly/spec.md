## MODIFIED Requirements

### Requirement: An apply is recorded before its first write
Before the first write of an apply of the whole render, takeovers apart, the reconciler MUST store in one status write `status.applyStartedAt` and, in `status.inventory`, the union of the entries it held and the objects about to be applied. It MUST send no apply when that write fails. `status.applyStartedAt` MUST be cleared only by a reconcile whose apply and prune succeeded. A restore of missing objects records its objects and sets no mark. A reconcile that applies nothing writes neither.

#### Scenario: The controller stops during an apply
- **GIVEN** a controller that stops after it stored the record
- **WHEN** the next controller reconciles the object
- **THEN** it applies the whole render, also when every digest matches, and clears `status.applyStartedAt`

#### Scenario: A failed apply of an earlier controller
- **GIVEN** a status without `applyStartedAt` whose apply or prune failure counter is above zero and whose attempted render digest is not the applied one
- **WHEN** the controller reconciles
- **THEN** it treats the apply as unfinished
