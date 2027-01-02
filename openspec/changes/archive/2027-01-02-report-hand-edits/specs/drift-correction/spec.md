## MODIFIED Requirements

### Requirement: A rollout setting decides whether changed values are put back
A ModuleInstance and a ModulePackage SHALL have an optional field `spec.rollout.driftCorrection` with the values `None`, `Report` and `Undo`. An absent field SHALL mean `None`. With `None` and `Report` the controller MUST NOT write an object because it differs from the render. With `None` it MUST NOT watch the objects of the app.

#### Scenario: Without the field an edit stays
- **GIVEN** a Ready ModuleInstance without `spec.rollout.driftCorrection`
- **WHEN** the replica count of its Deployment is changed with `kubectl scale`
- **THEN** the changed count is still there after the next reconcile that compares
- **AND** `Drifted` is `True` with reason `DriftDetected`

#### Scenario: None is the same as no field
- **WHEN** the field is `None`
- **THEN** the instance behaves as without the field

#### Scenario: Another value is refused
- **WHEN** a ModuleInstance is created with the value `Always`
- **THEN** the API server refuses it

## ADDED Requirements

### Requirement: Report names what Undo would put back
With `Report`, `Drifted` SHALL become `True` with reason `DriftDetected` within seconds after an edit that `Undo` would put back, and SHALL name the object, each field and the program, as `DriftUndone` does. The controller MUST NOT write the object, dry runs aside, and MUST NOT emit `DriftUndone` or `DriftUndoGivenUp`.

#### Scenario: A changed and an added value
- **GIVEN** a Ready ModuleInstance with `Report`
- **WHEN** its Deployment is scaled and gets a variable with `kubectl`
- **THEN** `Drifted` names `.spec.replicas` as changed and the variable as added, within 5 seconds of the first edit and 15 of the second
- **AND** both stay, and `Ready` stays `True`

#### Scenario: A restart
- **WHEN** `kubectl rollout restart` runs
- **THEN** `Drifted` stays `False`

#### Scenario: A deleted object
- **WHEN** a Service is deleted
- **THEN** `Drifted` names it as deleted, and it is created again when the instance renders the next time

#### Scenario: A port and something else
- **WHEN** another program changed a port of the Deployment, so that Kubernetes refuses the comparison, and it is scaled with `kubectl`
- **THEN** `Drifted` names the port and `.spec.replicas`, and with `Undo` so does `DriftUndone`

#### Scenario: From Report to Undo
- **WHEN** the field is set from `Report` to `Undo`
- **THEN** what was reported goes back

### Requirement: A report stands until the object is as rendered
`Drifted` SHALL go on naming each object that differs until that one is as rendered. An edit of an object that was compared less than 10 seconds ago SHALL be reported at the latest when they are over.

#### Scenario: Two objects
- **WHEN** a second object is edited after the first was reported
- **THEN** `Drifted` names both

#### Scenario: The edit is taken back by hand
- **WHEN** somebody sets the rendered values again
- **THEN** `Drifted` is `False` with reason `InSync` without a periodic reconcile

### Requirement: Drifted answers also when nothing differs
With `Report` or `Undo`, `Drifted` SHALL be `False` with reason `InSync` when the last comparison found no difference. Without them the condition SHALL be absent then, as before.

#### Scenario: After the apply
- **WHEN** a ModuleInstance with `Undo` was applied
- **THEN** `Drifted` is `False` with reason `InSync`

#### Scenario: After an undo
- **WHEN** a value was put back
- **THEN** `Drifted` is `False` with reason `InSync`

#### Scenario: The setting is taken off
- **WHEN** the field is set to `None` on an instance that is in order
- **THEN** the condition `Drifted` is gone

#### Scenario: The instance goes to the CLI
- **WHEN** `spec.owner` is set to `cli`
- **THEN** `Drifted` is not `InSync` any more, because nobody looks

#### Scenario: The instance is suspended
- **WHEN** `spec.suspend` is set on an instance that is in order
- **THEN** `Drifted` is not `InSync` any more

### Requirement: Drifted does not say that nothing differs while nobody compares
While the app is not compared because a reconcile failed, `Drifted` SHALL NOT be `False`: it SHALL be `Unknown` with the reason of that failure, as `Ready` names it. This holds for a version that does not render or apply, for a source and for a package in `spec.dependsOn` that are not `Ready`, and for a render that only an undo needs. What was found to differ before SHALL stay named. The next comparison SHALL replace the answer.

#### Scenario: A new version does not render
- **GIVEN** an instance with `Undo` that is in order
- **WHEN** its new version does not render
- **THEN** `Drifted` is `Unknown` with the reason `RenderFailed`, and `InSync` again after the next good reconcile

#### Scenario: The source of a package is not Ready
- **WHEN** the source of a package with `Undo` is not `Ready`
- **THEN** `Drifted` is `Unknown`, and an edit goes back when the source is `Ready`

### Requirement: A missing right to watch is reported
When the API server forbids the list or the watch of a kind of the app, and nothing differs, `Drifted` SHALL be `False` with reason `WatchForbidden`. The message SHALL name the ServiceAccount, the rights `list` and `watch`, the resource and the namespace, and how often the whole app is looked at. An edit SHALL then be found at the latest after that time. When the right is given, `Drifted` SHALL become `InSync` without a change of the instance.

#### Scenario: An account without watch
- **GIVEN** a ModuleInstance with `Undo` and `spec.interval: 10s` whose ServiceAccount may not watch Deployments
- **WHEN** its Deployment is scaled
- **THEN** `Drifted` has the reason `WatchForbidden` and names `deployments.apps`, and the count goes back at the next look at the whole app

#### Scenario: The right is given
- **WHEN** the ServiceAccount gets the right
- **THEN** `Drifted` becomes `InSync`, and the next edit goes back within seconds

#### Scenario: Something differs too
- **GIVEN** the same account with `Report`
- **WHEN** the scaled Deployment was found
- **THEN** the reason is `DriftDetected`, and the message names the missing right at its end
