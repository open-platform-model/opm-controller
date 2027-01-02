## ADDED Requirements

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
