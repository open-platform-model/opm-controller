## ADDED Requirements

### Requirement: The managed-by label names the controller after a takeover
When a ModuleInstance reconcile renders, finds every digest unchanged, and reads on its own object of `status.inventory` a managed-by label with the value of another OPM runtime (the cli, or the value that OPM stamped before each runtime had its own), the controller SHALL apply the whole render, as it does when a digest changed.
An object is the instance's own when its UUID label holds the identity of the instance, or when it has no UUID label.

#### Scenario: A takeover updates the label once

- **GIVEN** a ModuleInstance whose objects the cli applied, with the digests of the same render in its status
- **WHEN** `spec.owner` changes from `cli` to `controller` and the controller reconciles
- **THEN** every rendered object carries the managed-by value of the controller
- **AND** the outcome is `Applied`, no `Drifted` condition is left, and no `NoOp` event is emitted
- **AND** the next reconcile that renders is a `NoOp` and writes no object

#### Scenario: A value that names no OPM runtime is drift

- **GIVEN** a Ready ModuleInstance with unchanged digests
- **WHEN** a person or another tool changes the label of an object to a value that names no OPM runtime, or removes the label
- **THEN** the controller applies nothing and `Drifted=True` reports the object

#### Scenario: An object with another instance's UUID does not count

- **GIVEN** a Ready ModuleInstance with unchanged digests, and an object of its inventory that carries the value of the cli and the UUID label of another instance
- **WHEN** the controller reconciles, and no other object needs the label update
- **THEN** the controller applies nothing and `Drifted=True` reports the object

### Requirement: The label update writes only allowed objects and runs no expired Job
The controller SHALL take the managed-by label from the read that the apply verdict needs, and SHALL send no extra read. An object that the verdict does not allow SHALL NOT cause a label update and SHALL NOT be written by one. A label update SHALL NOT create an expired Job again.

#### Scenario: An object that is being deleted does not count

- **GIVEN** an inventoried object that is being deleted and carries the value of the cli, beside another object with that value
- **WHEN** the controller reconciles with unchanged digests
- **THEN** the other object gets the value of the controller, the object that is being deleted is not written and stays in the inventory
- **AND** `Ready` does not change to `ApplyRefused`

#### Scenario: An expired Job is not run again

- **GIVEN** a takeover of an instance whose rendered Job sets `ttlSecondsAfterFinished` and no longer exists
- **WHEN** the controller applies the render to update the label
- **THEN** the Job is not created and leaves `status.inventory.entries`

### Requirement: The label update waits for a drift detection that works
When drift detection fails, the controller SHALL NOT apply an unchanged render to update the managed-by label, because it does not know which Jobs expired. The next reconcile that renders decides again.

#### Scenario: The dry-run fails after a takeover

- **WHEN** a reconcile with unchanged digests reads the value of the cli on an object and the dry-run of drift detection fails
- **THEN** nothing is applied and `Ready` does not change

### Requirement: The label update runs at most once per render
A reconcile that skips its render SHALL NOT update the managed-by label. So when something writes the value of another OPM runtime back after each apply, the controller SHALL apply at most once per drift render interval while the inputs do not change, and SHALL NOT requeue sooner because of it.

#### Scenario: A webhook writes the other value back

- **GIVEN** a rolled-out instance with the render skip on, and a webhook that sets the label of an object to the value of the cli on every write
- **WHEN** the controller applied the render and reconciles again within the drift render interval
- **THEN** the reconcile skips its render and writes no object
