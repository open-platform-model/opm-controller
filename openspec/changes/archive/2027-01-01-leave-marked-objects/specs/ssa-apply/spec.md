## ADDED Requirements

### Requirement: An apply leaves a mark alone that a user set
When the render does not hold the annotation `opmodel.dev/keep` for an object, and the managed fields of the live object name a manager that is no OPM runtime for it, the controller MUST NOT remove or change the annotation in any reconcile, and MUST NOT take over the field from that manager.

#### Scenario: A mark set with kubectl outlives every reconcile
- **GIVEN** an instance with `spec.prune: true` and an own object that a user marked with `kubectl`, whose module does not set the mark
- **WHEN** the controller reconciles with nothing changed, with a changed setting that changes this object, with a new version of the module, and after a restart, and the instance is then deleted
- **THEN** after each step the object has the mark, the same manager of the mark and the same UID, and after the delete it is still there

### Requirement: A mark does not keep a finished task from running anew
A Job that is finished, is the instance's own and whose task a new render changed MUST be replaced also when it is marked with `opmodel.dev/keep`.

#### Scenario: A marked finished Job whose task changed
- **GIVEN** a finished Job of the instance that is marked `true`
- **WHEN** a render with a changed task of the same name is applied
- **THEN** the Job has a new UID and holds the new task
