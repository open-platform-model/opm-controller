## ADDED Requirements

### Requirement: A render does not hold the work that needs none
Each of the two reconcilers MUST reconcile more objects at once than there are render slots. At most a bounded number of reconciles MUST block for a slot, each for a bounded time, the longest-waiting objects first; every other one MUST end without an attempt and ask again shortly.

#### Scenario: Another object during a slow render
- **GIVEN** one slot, held by a render that takes long
- **WHEN** another object that needs no render is deleted or suspended
- **THEN** it is handled without waiting for the render

### Requirement: A waiting object says what it waits for
An object that has waited 5 seconds for a slot, and whose spec was not observed, has a reconcile request pending or has no verdict yet, MUST report `Ready=Unknown` with reason `WaitingForRender` and a message that names what is being rendered. A Ready or failed object with nothing pending MUST keep its status.

#### Scenario: A new instance behind a slow render
- **WHEN** a new instance waits longer than 5 seconds for a slot
- **THEN** its `Ready` message names the object that is being rendered

## MODIFIED Requirements

### Requirement: The manager takes --max-concurrent-renders and builds one pool of render slots
The manager SHALL accept `--max-concurrent-renders` (integer, default 1) and SHALL construct from it one pool of render slots shared by the ModuleInstance and ModulePackage reconcilers, so the flag is the maximum number of renders in flight across the whole process, both kinds together.

#### Scenario: Default keeps reconciles serial

- **WHEN** the manager starts without the flag
- **THEN** at most one render is in flight across both kinds

#### Scenario: Raising the bound allows overlap

- **WHEN** the manager starts with `--max-concurrent-renders=4`
- **THEN** at most four renders are in flight across both kinds together

#### Scenario: Both kinds share the slots

- **WHEN** the manager runs with `--max-concurrent-renders=1` and a ModuleInstance and a ModulePackage are enqueued at the same time
- **THEN** one renders while the other waits for the slot, and both reach Ready

## REMOVED Requirements

### Requirement: Each controller uses the render flag as its maximum concurrent reconciles
**Reason**: One slow render held the only worker.
**Migration**: "A render does not hold the work that needs none".
