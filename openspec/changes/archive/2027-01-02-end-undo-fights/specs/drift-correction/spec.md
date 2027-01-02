## ADDED Requirements

### Requirement: Undoing the same again waits longer each time
With `Undo`, the first undo of a field SHALL come at once. When the same field of an object differs again, the next undo SHALL wait until 10 seconds after the last one, and each further one twice as long, at most `--drift-max-pause` (default one hour). An object that is deleted again and again SHALL be created again after the same pauses.

#### Scenario: Another program sets its value again each time
- **GIVEN** a ModuleInstance with `Undo` and a program that sets the replica count again after each undo
- **WHEN** the count was put back three times
- **THEN** the second undo came 10 seconds after the first, and the third 20 seconds after the second

#### Scenario: The longest pause is set
- **WHEN** the controller runs with `--drift-max-pause=15s`
- **THEN** no pause is longer than 15 seconds

#### Scenario: Deleted again and again
- **WHEN** a program deletes a Service each time it was created again
- **THEN** the pauses grow in the same way

### Requirement: A pause is reported and holds up nothing else
During a pause `Drifted` SHALL be `True` and name the object, the field, the program, the number of undos and the time of the next one. A pause MUST NOT hold up another object. The controller MUST NOT compare the object for each further edit during a pause: what is edited meanwhile goes back with the end of the pause.

#### Scenario: Another object during a pause
- **WHEN** a ConfigMap of the same instance is edited during a pause of the Deployment
- **THEN** the ConfigMap is put back within 5 seconds, and the Deployment is not written

#### Scenario: Another field after an undo
- **WHEN** a label of a Deployment is changed by hand just after its replica count was put back
- **THEN** the label goes back at once

#### Scenario: Many writes during a pause
- **WHEN** a program writes the object ten times during one pause
- **THEN** the controller compares the object once until the pause is over

### Requirement: The controller gives in after a number of undos
When a field differs again after it was put back `--drift-max-tries` times (default 20), the controller SHALL NOT write that object again. An undo that the API server refuses SHALL count as a try, until one is accepted. `Drifted` SHALL be `True` with reason `DriftUndoGivenUp` and name the object, the field and the program, and one Warning event `DriftUndoGivenUp` SHALL name them with the number of tries. `Ready` MUST keep its value. The other objects SHALL be put back as before.

#### Scenario: The end
- **GIVEN** `--drift-max-tries=3`
- **WHEN** a program sets its value again after the third undo
- **THEN** the value of the program stays, `Drifted` has the reason `DriftUndoGivenUp`, and there is one such event

#### Scenario: A policy refuses the undo
- **GIVEN** `--drift-max-tries=3`
- **WHEN** the API server refuses each undo of an object
- **THEN** the pauses between the tries grow, and after the third one `Drifted` has the reason `DriftUndoGivenUp` and names the object and the reason of the refusal

#### Scenario: Another object after the end
- **WHEN** another object of the instance is edited afterwards
- **THEN** it is put back, and `Drifted` still names the first one

### Requirement: The count begins anew
The controller SHALL forget the undos of a ModuleInstance when a new version is applied and when a reconcile is requested with `opmodel.dev/reconcile-requested-at`, and those of an object when the rendered values have held for one hour. The next undo SHALL then come at once. A render that only `--drift-render-interval` asked for MUST NOT forget them.

#### Scenario: A reconcile request
- **GIVEN** an object that the controller gave in for
- **WHEN** `opmodel.dev/reconcile-requested-at` is set
- **THEN** the object is put back, and `Drifted` is no longer `DriftUndoGivenUp`

#### Scenario: A new version
- **WHEN** a new version of the module is applied
- **THEN** its values are in place, and a further change is put back at once

#### Scenario: The value held
- **GIVEN** a field that was put back several times
- **WHEN** it holds for the set time and is then changed
- **THEN** it goes back at once

#### Scenario: The value is right again after the end
- **GIVEN** an object that the controller gave in for
- **WHEN** the other program is gone and somebody sets the rendered value
- **THEN** `Drifted` is no longer `True` after the next comparison of every object

### Requirement: The limits are flags of the controller
The controller SHALL have the flags `--drift-max-tries` and `--drift-max-pause`. It SHALL refuse to start with a number of tries below 1 or a pause of zero or less, and name the flag.

#### Scenario: A wrong value
- **WHEN** the controller starts with `--drift-max-tries=0`
- **THEN** it ends with an error that names `--drift-max-tries`
