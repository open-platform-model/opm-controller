## ADDED Requirements

### Requirement: An apply does not take off a keep mark that a user set by hand
When the render sets `opmodel.dev/keep` to another value than the live object has, and the library says that the live object is marked by hand, the controller MUST leave the annotation out of what it checks and applies, so that the mark stays with its value. A Job that is replaced MUST be created with the rendered value. The controller MUST NOT change the digest of the render or the inventory for it.

#### Scenario: A mark set by hand over the false of the module
- **GIVEN** a ModuleInstance or ModulePackage whose module writes `false` on a ConfigMap, and a user who set `true` with `kubectl annotate --overwrite`
- **WHEN** a changed setting or a new version of the module is applied
- **THEN** the other changes are applied, and the annotation is still `true`

#### Scenario: A wrong value of the module over a mark set by hand
- **GIVEN** an object that a user marked `true` by hand
- **WHEN** a version of the module that writes `False` is applied, and then one that writes `false` or that has no annotation
- **THEN** the annotation is `true` after each apply, and only the user holds it

#### Scenario: A wrong value set by hand under the true of the module
- **GIVEN** an object that a user marked `ture` by hand
- **WHEN** a version that writes `true` is applied
- **THEN** the annotation is still `ture`, and an `InvalidMark` event names it

#### Scenario: A finished Job that is replaced
- **GIVEN** a finished Job that a user marked `ture` by hand, and a render with a changed task and the value `true`
- **WHEN** the render is applied
- **THEN** the new Job has the value `true`

#### Scenario: The object stays when the app goes
- **GIVEN** an object that a user marked `true` by hand under a module that writes `false`, after an apply and a restart of the controller
- **WHEN** the instance is deleted with `spec.prune: true`
- **THEN** the object stays with the UID it had

#### Scenario: A mark that both hold
- **GIVEN** an object that an earlier version of the module marked `true`, and whose managed fields name a user for the annotation too
- **WHEN** a version that writes `false` is applied
- **THEN** the annotation is still `true`

#### Scenario: A wrong value set by hand
- **GIVEN** a module that writes `false` and a user who set `ture` by hand
- **WHEN** a changed render is applied
- **THEN** the annotation is still `ture`, and an `InvalidMark` event names it

#### Scenario: A mark and a takeover in the same apply
- **GIVEN** a Deployment whose port was changed with `kubectl`, and a module that writes `false`
- **WHEN** a user sets `true` before the apply, or between its check and its takeover of the port
- **THEN** the Deployment has the port of the render, and the annotation is still `true`

#### Scenario: A wrong mark that is taken off during the apply
- **GIVEN** a Deployment whose port was changed with `kubectl` and that a user marked `ture`, and a module that writes `true`
- **WHEN** the user takes the mark off between the check of the apply and its takeover of the port
- **THEN** the annotation is `true`

#### Scenario: A forced recreate
- **GIVEN** an instance with `spec.rollout.forceConflicts: true`, a module that writes `false` and a user who set `true` by hand
- **WHEN** the API server refuses the update of the object as immutable
- **THEN** the apply is refused, and the object stays

#### Scenario: A forced recreate after the mark was taken off
- **GIVEN** that instance with a module that writes `true` and a user who set `ture` by hand
- **WHEN** the user takes the mark off between the check and the write, and the API server refuses the update as immutable
- **THEN** the object is not deleted

### Requirement: A new version takes off the keep mark of an earlier version
When only OPM runtimes hold the annotation `opmodel.dev/keep` of the live object, an apply MUST write the rendered value.

#### Scenario: The module turns true to false
- **GIVEN** an object that an earlier version of the module marked `true`, and no mark set by hand
- **WHEN** a version that writes `false` is applied, and the instance is then deleted with `spec.prune: true`
- **THEN** the object is deleted

#### Scenario: A user sets the value that the module already set
- **GIVEN** an object that the module marked `true`, and a user who then ran `kubectl annotate --overwrite` with `true`, which changes nothing, so the managed fields do not name the user
- **WHEN** a version that writes `false`, or that no longer sets the annotation, is applied
- **THEN** the mark is gone

### Requirement: An apply without the live object leaves a false keep mark out
When the controller could not read the live object and the apply goes on, it MUST leave an `opmodel.dev/keep` of `false` out of what it applies, and MUST apply any other value. An object that does not exist MUST be created with the rendered value.

#### Scenario: An object that cannot be read
- **GIVEN** an app that brings a webhook, an object of it that is marked by hand and whose read answers with a server error, and a module that writes `false`
- **WHEN** the apply goes on
- **THEN** the mark is still there

#### Scenario: A new object
- **GIVEN** a module that writes `false` on an object that does not exist
- **WHEN** the render is applied
- **THEN** the object is created with the value `false`
