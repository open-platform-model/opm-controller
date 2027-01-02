# drift-correction Specification

## Purpose

Drift correction puts back what somebody changed on the objects of a ModuleInstance or a ModulePackage, or only names it, when `spec.rollout.driftCorrection` asks for it. It says which changes go back, which stay, and when the controller gives in to another program.

## Requirements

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

### Requirement: Undo removes what kubectl added
With `Undo`, a field or a list entry of an object of a ModuleInstance that a manager of `kubectl` holds, that the render does not set and that no other program holds too, SHALL be removed within seconds. It SHALL be named in the `DriftUndone` event with the program that added it. What a program other than `kubectl` added MUST stay. `Drifted` MUST NOT name an addition while the setting is `None`.

#### Scenario: A label and a variable
- **WHEN** a label is added with `kubectl label` and a variable with `kubectl set env`
- **THEN** both are gone within 5 seconds, and events name both with their programs

#### Scenario: A container
- **WHEN** a container is added to a Deployment with `kubectl edit`
- **THEN** it is removed, and the event names `.spec.template.spec.containers[name="debug"]` once and not each field below it

#### Scenario: A key of a Secret
- **WHEN** a key is added to a Secret with `kubectl`
- **THEN** the key is removed, and the event holds no value

#### Scenario: Another program added it
- **WHEN** a program other than `kubectl` adds a label, and `kubectl` adds another one
- **THEN** the label of the program stays and the one of `kubectl` goes

#### Scenario: With None it stays and is not reported
- **WHEN** a label is added with `kubectl` to an object of an instance without the field
- **THEN** it stays, and `Drifted` is not `True`

### Requirement: Undo leaves a restart alone
The mark that `kubectl rollout restart` writes on the pod template SHALL NOT be removed and SHALL NOT be reported, also when other edits on the same object are undone.

#### Scenario: Only a restart
- **WHEN** `kubectl rollout restart` runs on a Deployment
- **THEN** no write is sent to it and no event is emitted

#### Scenario: A restart and a scale
- **WHEN** a Deployment is restarted and scaled with `kubectl`
- **THEN** the replica count goes back and the mark of the restart stays

### Requirement: Undo leaves the annotations of OPM alone
An annotation of an object that begins with `opmodel.dev/` and that the render does not set MUST NOT be removed or reported, whoever wrote it. Where the render sets it, its value counts like any other, except that a mark `opmodel.dev/keep` set by hand stays over another value of the render, as in an apply (`ssa-apply`).

#### Scenario: Set by hand
- **WHEN** the annotation `opmodel.dev/note` is added with `kubectl` beside another annotation
- **THEN** `opmodel.dev/note` stays and the other one goes

#### Scenario: Set by the module
- **WHEN** the module sets `opmodel.dev/note` and its value is changed by hand
- **THEN** the value of the module comes back

#### Scenario: A mark to stay that was set by hand
- **GIVEN** an object whose module writes `opmodel.dev/keep: "false"` and that somebody marked with `"true"`
- **WHEN** a value of it is changed by hand
- **THEN** the value goes back, the mark stays with its owner, nothing reports it, and the object is not deleted

### Requirement: Undo leaves finalizers and owners alone
A finalizer or an owner reference that was added to an object by hand MUST NOT be removed or reported, because it says how the object is deleted and is no value of the module.

#### Scenario: A finalizer
- **WHEN** a finalizer is added to a ConfigMap with `kubectl edit`
- **THEN** it stays and no event is emitted

### Requirement: A replica count that the module leaves open stays
When the render of an object has no `spec.replicas`, a count that `kubectl` set MUST NOT be removed, because its removal would scale the app to the default of one.

#### Scenario: The module leaves the count open
- **GIVEN** a Deployment without `spec.replicas` in the render
- **WHEN** it is scaled to 4 with `kubectl`
- **THEN** it stays at 4 and no event is emitted

### Requirement: A changed port goes back
With `Undo`, a port that `kubectl` or another program changed SHALL go back, also when the API server refuses the apply of the render at first because the changed entry is in the way.

#### Scenario: Changed with kubectl
- **WHEN** the port of a Service is changed with `kubectl edit`
- **THEN** the port of the module is the only one, and the event names the changed entry and `kubectl-edit`

#### Scenario: Changed by another program
- **WHEN** another program changes the port of a container
- **THEN** it goes back, and the event names that program

### Requirement: Undo writes an addition away only when the object is accepted
Before the controller takes over an addition, the API server SHALL have accepted the render of the object in a dry run. When it refuses, nothing is taken over and nothing is written. Undoing MUST NOT delete an object to make it anew.

#### Scenario: A policy refuses the object
- **WHEN** a label was added with `kubectl` and a policy refuses each write of the object
- **THEN** the managed fields of the object stay as they are, and `Drifted` names the object

#### Scenario: The controller stops between the takeover and the apply
- **GIVEN** an addition whose ownership was taken over and that was not removed yet
- **WHEN** the object is compared again
- **THEN** the addition is removed

### Requirement: Undo leaves a StatefulSet on the disk that it uses
When a volume of a StatefulSet was moved to another claim by hand, undoing MUST NOT move it back, because the data is on the claim that it uses now. `Drifted` SHALL name the object and say why.

#### Scenario: A volume moved to another claim
- **WHEN** the claim of a volume of a StatefulSet is changed with `kubectl patch`
- **THEN** the StatefulSet keeps that claim, and `Drifted` names it with the reason

### Requirement: A deleted object comes back within seconds
With `Undo`, a deleted object of a ModuleInstance SHALL be created again without waiting for a periodic reconcile.

#### Scenario: A deleted Service
- **WHEN** a Service of a Ready instance is deleted
- **THEN** it exists again within 5 seconds

### Requirement: A finished Job is not run again
A Job without `ttlSecondsAfterFinished` that had finished MUST NOT be created again: when the instance was `Healthy` before the Job was missing, or the controller saw the Job completed since the last apply, the Job counts as finished and leaves `status.inventory`. Else the Job is created again as with every setting. What the controller saw is kept in memory, so after its start only `Healthy` and the Jobs that it sees from then on count.

#### Scenario: A deleted Job that had finished
- **GIVEN** a `Healthy` instance with a completed Job without a TTL
- **WHEN** the Job is deleted
- **THEN** it is not created again, and the instance stays `Healthy`

#### Scenario: A deleted Job that had finished in an app that does not work
- **GIVEN** an instance with a completed Job and a Deployment that is not ready
- **WHEN** the Job is deleted
- **THEN** it is not created again

#### Scenario: A Job that is deleted as soon as it finished
- **GIVEN** an instance with a Deployment that is not ready and a Job that runs
- **WHEN** the Job completes and is deleted before `Healthy` was judged again
- **THEN** it is not created again

#### Scenario: A deleted Job that had not finished
- **GIVEN** an instance that is not `Healthy` because its Job has not completed
- **WHEN** the Job is deleted
- **THEN** it is created again

### Requirement: A failed render for a deleted object leaves the rest alone
Only a render creates a deleted object. When that render fails, `Ready` SHALL stay as it is, the controller SHALL try again, and edits of the other objects SHALL still go back.

#### Scenario: A deleted Service while nothing renders
- **GIVEN** a Ready instance, and a registry that does not answer
- **WHEN** its Service is deleted and another object is edited
- **THEN** the instance stays `Ready`, the edit goes back, and the Service exists again after the registry answers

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

### Requirement: Undo leaves the fields alone that an object names
With `Undo`, a field that `opmodel.dev/unmanaged-fields` names MUST NOT be put back or removed, whoever set the annotation, and the other fields of the object SHALL go back. When the annotation goes away, the value of the module SHALL come back within seconds. Where the render sets the annotation, an edit of the annotation itself goes back.

#### Scenario: Named after a fight
- **GIVEN** a Deployment whose count another program set to 5 again and again
- **WHEN** the annotation with `.spec.replicas` is set with `kubectl`
- **THEN** the count stays 5, and `Drifted` is `False`

#### Scenario: Another field of the object
- **WHEN** the image of that Deployment is changed by hand
- **THEN** the image goes back and the count stays 5

#### Scenario: An added variable
- **WHEN** a variable that was added with `kubectl` is named
- **THEN** it stays

#### Scenario: The annotation goes away
- **WHEN** the annotation is removed
- **THEN** the count of the module comes back within 5 seconds

#### Scenario: The module sets the annotation
- **WHEN** the annotation of the render is removed by hand
- **THEN** it comes back, and the named field keeps its value

### Requirement: Drifted names what is left alone
With `Report` or `Undo`, the message of `Drifted` SHALL name each object with the fields that are left alone and differ from the render, and the lines of the annotation that name no field. It MUST NOT contain a value.

#### Scenario: In order but for a named field
- **WHEN** only the named count differs
- **THEN** `Drifted` is `False` with reason `InSync` and its message names the Deployment and `.spec.replicas`

#### Scenario: A typing error
- **WHEN** the annotation holds `.spec.replica` and `.spec.replicas`
- **THEN** the second line counts, and the message names the first

### Requirement: A refused undo names the invalid field
When the API server refuses an undo as invalid, `Drifted` SHALL name the fields that the API server calls invalid, and MUST NOT quote its message. A conflict with a write of another program MUST NOT count as a try.

#### Scenario: A named field that is required and missing
- **GIVEN** an object whose live copy lacks a field that Kubernetes requires with the render, and that names this field
- **WHEN** an undo of it is refused
- **THEN** `Drifted` is `True` and names the field that is required

### Requirement: Naming a field is seen at once
A change of `opmodel.dev/unmanaged-fields` on an object SHALL be looked at within seconds, also while its next undo waits and after the controller gave in. When the object is then as it should be, the undos before SHALL be forgotten.

#### Scenario: The annotation goes away after a fight
- **GIVEN** an object whose field was put back several times and then named
- **WHEN** the annotation is removed
- **THEN** the value of the module comes back within 5 seconds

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

### Requirement: A package gets what an instance gets
Every requirement of this capability about a ModuleInstance SHALL hold for a ModulePackage with the same setting, unless one names a field that only a ModuleInstance has (`spec.owner`). In place of the interval of an instance its `spec.interval` SHALL count, and without it the default of a package, 5 minutes.

#### Scenario: A scaled Deployment and an added label
- **GIVEN** a Ready ModulePackage with `Undo`
- **WHEN** its Deployment is scaled and gets a label with `kubectl`
- **THEN** both are gone within 5 seconds each, and `DriftUndone` events on the package name them
- **AND** no artifact is fetched and nothing is rendered

#### Scenario: Report
- **GIVEN** a Ready ModulePackage with `Report`
- **WHEN** its Deployment is scaled
- **THEN** `Drifted` on the package names `.spec.replicas` and `kubectl`, and the count stays

#### Scenario: A deleted Service with Report
- **WHEN** a Service of a package with `Report` is deleted
- **THEN** `Drifted` names it as deleted, and the next render creates it again, not the edit

#### Scenario: A deleted Service
- **WHEN** a Service of a package with `Undo` is deleted
- **THEN** it exists again within seconds

#### Scenario: A finished Job
- **WHEN** a finished Job of a Healthy package with `Undo` is deleted
- **THEN** it is not run again

#### Scenario: A fight
- **WHEN** another program sets a value of a package with `Undo` again after each undo
- **THEN** the pauses grow, and after the number of tries `Drifted` is `True` with `DriftUndoGivenUp`

#### Scenario: A named field
- **GIVEN** a Deployment of the package whose render names `.spec.replicas` in `opmodel.dev/unmanaged-fields`
- **WHEN** it is scaled and labelled by hand
- **THEN** the count stays, the label goes, and `Drifted` is `InSync` and names the field

#### Scenario: A missing right
- **WHEN** the ServiceAccount of the package may not watch Deployments
- **THEN** `Drifted` is `False` with `WatchForbidden`, and an edit goes back at the next `spec.interval`

### Requirement: An edit of a package is held against the artifact that the source serves
An undo of a ModulePackage SHALL write only values of the render of the artifact that its source serves at that time. The one exception is a new version that waits for a package to be healthy: until it is applied, the last applied render counts.

#### Scenario: A new artifact and an edit
- **GIVEN** a package with `Undo` whose source serves a new artifact
- **WHEN** an object is edited
- **THEN** the new artifact is rendered and applied, and no value of the earlier one is written

### Requirement: A package that does nothing undoes nothing
While a ModulePackage is suspended, by `spec.suspend` or by the annotation on its namespace, is being deleted, has a source that is not Ready or is gone, or waits for a package in `spec.dependsOn` that is not Ready, the controller MUST NOT put an edit back. When that ends the edit SHALL go back without another edit.

#### Scenario: A suspended package
- **WHEN** an object of a suspended package is edited
- **THEN** the edit stays and `Drifted` is not `InSync`
- **AND** it goes back after the package resumes

#### Scenario: A source that is not Ready
- **WHEN** an object is edited while the source of the package is not Ready, and later the source serves the same artifact again
- **THEN** the edit stays until then, and goes back after it

#### Scenario: A package that waits
- **GIVEN** a package with `Undo` that depends on one that is not Ready
- **WHEN** an object is edited, and later the other package is Ready
- **THEN** the edit stays until then, and goes back after it

### Requirement: An instance and a package of the same name do not meet
An edit of an object of a ModulePackage SHALL be put back also when a ModuleInstance of the same name and namespace exists, and the other way round.

#### Scenario: The same name twice
- **GIVEN** a ModuleInstance and a ModulePackage with the same name in one namespace, both with `Undo`, with different objects
- **WHEN** an object of each is edited
- **THEN** both edits go back, and each event is on the owner of the object

### Requirement: Edits are undone while a new version waits
While a new version of a ModulePackage waits for a package to be healthy (`modulepackage-depends-on`), the controller SHALL go on with `Undo` and `Report` against the last applied render, as far as it holds that render, and create a deleted object again with `Undo`. It MUST NOT write a value of the version that waits. When it does not hold that render, `Drifted` SHALL be `Unknown` with the reason `DependencyNotHealthy`.

#### Scenario: An edit during the wait
- **GIVEN** a package with `Undo` that depends on one with `waitFor: Healthy`, which is not healthy, and a new artifact that waits
- **WHEN** a Deployment of the package is scaled by hand
- **THEN** the count of the applied version is back within seconds
- **AND** no object carries a value of the new version

#### Scenario: A deleted object during the wait
- **GIVEN** the same package
- **WHEN** its Service is deleted
- **THEN** it exists again within seconds, as in the applied version

#### Scenario: The controller starts during the wait
- **WHEN** the controller starts while the new version waits, and a Deployment of the package is scaled by hand
- **THEN** the count stays, and `Drifted` is `Unknown` with `DependencyNotHealthy`
- **AND** the edit is gone when the new version is applied
