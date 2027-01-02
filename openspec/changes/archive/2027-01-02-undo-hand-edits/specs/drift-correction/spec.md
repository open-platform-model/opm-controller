## Purpose

Drift correction puts back what somebody changed on the objects of a ModuleInstance or a ModulePackage, or only names it, when `spec.rollout.driftCorrection` asks for it. It says which changes go back, which stay, and when the controller gives in to another program.

## ADDED Requirements

### Requirement: A rollout setting decides whether changed values are put back
A ModuleInstance and a ModulePackage SHALL have an optional field `spec.rollout.driftCorrection` with the values `None` and `Undo`. An absent field SHALL mean `None`. With `None` the controller MUST NOT write an object because it differs from the render, and MUST NOT watch the objects of the app.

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

### Requirement: Undo puts a changed value back within seconds
With `Undo`, a field of an object of a ModuleInstance that the render sets and whose value was changed SHALL get the rendered value back, whichever program changed it. The controller MUST act on the change of the object and MUST NOT wait for a periodic reconcile.

#### Scenario: A scaled Deployment goes back
- **GIVEN** a Ready ModuleInstance with `Undo` whose module sets 3 replicas
- **WHEN** the Deployment is scaled to 1 with `kubectl scale`
- **THEN** it has 3 replicas again within 5 seconds
- **AND** `Ready` stays `True` and `Drifted` is not `True`

#### Scenario: Another program changed the value
- **WHEN** a program other than `kubectl` changes the value of a field that the module sets
- **THEN** the rendered value comes back

#### Scenario: A removed value comes back
- **WHEN** a label that the module sets is removed by hand
- **THEN** the label comes back

#### Scenario: A field of another program stays
- **WHEN** another program adds a label that the module does not set, and a value of the module is undone on the same object
- **THEN** the label of that program stays

#### Scenario: The setting is turned on after the edit
- **GIVEN** a ModuleInstance without the field whose Deployment was scaled by hand
- **WHEN** the field is set to `Undo`
- **THEN** the replica count goes back without a further edit

#### Scenario: Two edits one after the other
- **WHEN** the same value is changed by hand again after it was put back
- **THEN** it is put back again, at the latest 10 seconds after the first time

### Requirement: An edit costs no render
The controller SHALL keep the objects of the last render of a ModuleInstance with `Undo` in memory while the inputs of the render are the same, and SHALL compare an edited object with them. It MUST compare only the edited objects when nothing but an edit woke the reconcile. The rendered objects MUST NOT be written to the cluster or to a file for this, because they can hold secret values.

#### Scenario: An undo does not render
- **GIVEN** a Ready ModuleInstance with `Undo` that was rendered by this controller process
- **WHEN** one of its objects is edited and put back
- **THEN** the renderer was not called

#### Scenario: Only the edited object is compared
- **WHEN** one of two Deployments is edited
- **THEN** the controller sends no write, dry run included, for the other one

#### Scenario: A new process renders once
- **GIVEN** a Ready ModuleInstance with `Undo` and a controller process that has not rendered it yet
- **WHEN** it reconciles for the first time
- **THEN** it renders, although its inputs did not change, and an edit made before goes back

#### Scenario: The render of a new process fails
- **GIVEN** the same instance, and a registry that does not answer
- **WHEN** it reconciles for the first time
- **THEN** its status stays as it is, except that `Drifted` does not say `InSync`, and the controller tries the render again

#### Scenario: Changed inputs are not compared with an old render
- **WHEN** the module version changes and an object is edited at the same time
- **THEN** the object ends as the new version renders it, and never as the old one did after the new one was applied

### Requirement: An instance that is not the controller's to change is left alone
The controller MUST NOT put anything back in a ModuleInstance that is suspended, by `spec.suspend` or by the annotation `opmodel.dev/suspend` on its namespace, is being deleted or belongs to the CLI, and MUST stop to watch its objects. After it resumes, the instance SHALL be compared again.

#### Scenario: A suspended instance keeps the edit
- **GIVEN** a ModuleInstance with `Undo` and `spec.suspend: true`
- **WHEN** its Deployment is scaled by hand
- **THEN** the changed count stays

#### Scenario: Resume puts it back
- **WHEN** `spec.suspend` is taken off that instance
- **THEN** the rendered count comes back

#### Scenario: The namespace is suspended
- **GIVEN** a ModuleInstance with `Undo` in a namespace with `opmodel.dev/suspend: "true"`, or with a value that is not allowed
- **WHEN** an object of it is edited
- **THEN** the edit stays, and it goes back when the annotation is gone

#### Scenario: The namespace is suspended while an edit waits for a render
- **GIVEN** a render that began before the annotation was set, and an edit that it would put back
- **WHEN** the render ends after the annotation was set
- **THEN** the edit stays

#### Scenario: An instance of the CLI keeps the edit
- **GIVEN** an instance with `Undo` whose `spec.owner` was changed to `cli`
- **WHEN** its Deployment is scaled by hand
- **THEN** the changed count stays

### Requirement: The objects are watched as the identity that applies them
The controller SHALL watch and read the objects with the ServiceAccount that applies them, where the instance has one, and only in the namespaces that hold objects of the app. It SHALL receive the metadata of the objects only. A watch that cannot be opened MUST NOT fail the reconcile.

#### Scenario: A ServiceAccount without the right to watch
- **GIVEN** a ModuleInstance with `Undo` whose ServiceAccount may not `list` and `watch` Deployments
- **WHEN** the instance reconciles
- **THEN** it is `Ready`, and an edit goes back at the next reconcile that compares

### Requirement: An undo that fails is tried again
When an edited object cannot be compared or written, `Drifted` SHALL be `True` and name it, `Ready` SHALL keep its value, and the controller SHALL try again without a new edit, after 10 seconds at the earliest. Only when the API server forbids every such comparison, `Drifted` SHALL be `Unknown` with reason `DriftCheckForbidden`. The other objects MUST be put back all the same.

#### Scenario: The write is refused once
- **WHEN** the API server refuses the write that puts a value back, and accepts the next one
- **THEN** the value comes back without a new edit
