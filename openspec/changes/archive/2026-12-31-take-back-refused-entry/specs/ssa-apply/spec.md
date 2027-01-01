## ADDED Requirements

### Requirement: An apply takes over the list entry that makes the API server refuse it
When the API server refuses objects of an apply before the first write, and each refusal comes from list entries, or fields in them, that `kubectl` or the OPM CLI owns and the render does not have, the controller MUST take over the ownership of exactly these, ask about these objects again, and apply. It MUST do so before it considers `spec.rollout.forceConflicts`. This holds for a ModuleInstance and a ModulePackage. An apply whose dry runs are all accepted MUST send no additional request.

#### Scenario: A port changed with kubectl
- **GIVEN** an app whose Deployment has the port 80 with the name `http`, changed to 8080 with `kubectl edit`
- **WHEN** the next render has the port 9090
- **THEN** the apply succeeds, and 9090 is the only port of that name

#### Scenario: The port of before the change
- **WHEN** the same Deployment is applied with port 80 again
- **THEN** the apply succeeds, and 80 is the only port of that name

#### Scenario: A rollout undone with kubectl
- **WHEN** `kubectl rollout undo` brought an earlier port back, and the next render has another one
- **THEN** the apply succeeds with the port of the render

#### Scenario: The app came from the CLI
- **WHEN** only `opm-cli` owns the port, and the controller applies another one
- **THEN** the apply succeeds with the port of the render

#### Scenario: Other list entries
- **WHEN** `kubectl` changed the port of a Service, pointed a variable to a Secret, or changed the source of a volume, the path of a mount or the kind of a probe
- **THEN** the apply succeeds, and the object has what the render says

#### Scenario: A fixed node port
- **WHEN** `kubectl` changed the port of a Service whose render fixes the node port, and the API server answers with an internal error for the node port that is there twice
- **THEN** the apply succeeds

#### Scenario: What was added by hand beside the entry
- **WHEN** a second port, a variable and a restart were added with `kubectl` beside the changed port
- **THEN** all of them are still there after the apply

#### Scenario: Applied again
- **WHEN** the same render is applied again
- **THEN** the object does not change, and nothing is taken over

#### Scenario: The object is not recreated under force
- **GIVEN** `spec.rollout.forceConflicts` is true
- **WHEN** the port that `kubectl` changed is applied with another number
- **THEN** the Deployment keeps its UID

### Requirement: Nothing is taken over when the apply stops
When one object of the apply stays refused, gets no answer, or may not be written with the rights of the identity that applies, the controller MUST take over nothing and MUST write no object. So it is for a claim or a taken-in object that only `spec.rollout.forceConflicts` would delete, and for an instance that another object owns. In a render that holds RBAC objects a missing right stops nothing, but the denial of a policy MUST. The message MUST name every refused object and the missing right.

#### Scenario: A mistake in another object
- **WHEN** the port of a Deployment can be taken over, and a Service of the same render is invalid
- **THEN** the ownership of the Deployment is as before, no object is written, and the message names both

#### Scenario: A right is missing for another object
- **GIVEN** an identity that may not patch the Service of the render
- **WHEN** the port of the Deployment can be taken over
- **THEN** the ownership of the Deployment is as before, no object is written, and the message names the missing right

#### Scenario: The render brings the missing right
- **GIVEN** a render whose ClusterRole grants the identity that applies the right to write its new Service
- **WHEN** the port of the Deployment can be taken over
- **THEN** it is taken over, the ClusterRole is written, and the apply succeeds as soon as the right holds

#### Scenario: A policy denies another object of a render that brings roles
- **GIVEN** a render that holds RBAC objects, and a policy that denies its new Service
- **WHEN** the port of the Deployment can be taken over
- **THEN** the ownership of the Deployment is as before, no object is written, and the message names the policy

#### Scenario: Another program holds a Service of a render that brings a webhook
- **WHEN** the port of the Deployment can be taken over, and `some-ui` owns the port of a Service with a fixed node port
- **THEN** the ownership of the Deployment is as before, no object is written, and the message names `some-ui`

#### Scenario: Another object owns the instance
- **GIVEN** two ModuleInstances of one identity, of which the first has applied
- **WHEN** the second renders a port that can be taken over
- **THEN** the ownership of the Deployment is as before, the second gets the reason `DuplicateOwner` and no `FieldsTakenBack` event

#### Scenario: A claim that force may not delete
- **GIVEN** `spec.rollout.forceConflicts` is true and `spec.dataPolicy` is not Delete
- **WHEN** the port of a Deployment can be taken over, and the update of a claim of the same render is refused
- **THEN** the ownership of the Deployment is as before, and the reason is `ClaimConflict`

### Requirement: A refusal names the other program that owns the entry
When a program other than `kubectl` and OPM owns the entry in the way, or a field in it, the refusal MUST stay, and its message MUST name the program and the field. That holds also for an internal error; in a render that brings a webhook, and in which nothing has to be taken over, such an object fails alone. The field MUST have the form in which Kubernetes prints it in a conflict. With `spec.rollout.forceConflicts` an object that is refused as invalid is deleted and created again.

#### Scenario: Another program holds the port
- **WHEN** `some-ui` owns port 8080 with the name `http`, and the render has 9090
- **THEN** the apply is refused, no object is written, and the message names `some-ui` and `.spec.template.spec.containers[name="web"].ports[containerPort=8080,protocol="TCP"]`

#### Scenario: Another program holds a detail of the port
- **WHEN** `kubectl` changed the port to 8080, and `some-ui` then set a host port on it
- **THEN** nothing is taken over, the apply is refused, and the message names `some-ui` and the port

#### Scenario: Another program holds a fixed node port
- **WHEN** `some-ui` owns the port of a Service whose render fixes the node port
- **THEN** the apply is refused, and the message names `some-ui` and the field

#### Scenario: Another program holds a fixed node port in an app that brings a webhook
- **WHEN** the render also holds a webhook configuration
- **THEN** the other objects are applied, and the error of the Service names `some-ui` and the field

#### Scenario: Another program and force
- **GIVEN** `spec.rollout.forceConflicts` is true
- **WHEN** `some-ui` owns the port of a Deployment, or only a host port on it
- **THEN** the Deployment is deleted and created again

### Requirement: A takeover holds only for the object that was read
When another writer changes an object between its read and its takeover, or changes the entry again right after it, the controller MUST read the object and ask about it again, three times at most, and MUST then end the apply as one without an answer.

#### Scenario: Another write in between
- **WHEN** the takeover gets a conflict once
- **THEN** the object is read again and the apply succeeds

#### Scenario: Conflicts without end
- **WHEN** each takeover gets a conflict
- **THEN** the apply stops after the third one, writes no object and is retried

### Requirement: A refusal after a takeover stops the apply
When the API server refuses the object after the takeover for another reason, the apply MUST stop with that reason, also with `spec.rollout.forceConflicts` and in a render that holds RBAC objects. No value of an object has changed then, and no apply is recorded in the status.

#### Scenario: Refused for another reason afterwards
- **WHEN** the takeover succeeds and the API server then refuses the object for another reason
- **THEN** the apply stops with that reason, and `status.applyStartedAt` is not set

### Requirement: A takeover without an answer is named
When the takeover gets no answer, or a conflict, the controller MUST read the object again. When the takeover is stored, the apply MUST go on and the event MUST name what was taken. When that cannot be told after a lost answer, the error MUST name the object, each field and the program that owned it.

#### Scenario: The connection breaks
- **WHEN** the API server stored the takeover and the answer is lost
- **THEN** the apply goes on, and the event names the field and `kubectl-edit`

#### Scenario: The object cannot be read either
- **WHEN** the answer is lost, and so is that of the read after it
- **THEN** the message names the field and `kubectl-edit`, and the next apply succeeds

### Requirement: A takeover that was begun is finished
When the controller is stopped during the takeovers of an apply, it MUST finish the one in hand, MUST log each one that it made, and MUST begin no other.

#### Scenario: The controller is stopped
- **WHEN** the controller is stopped while the first of two objects is taken over
- **THEN** the first takeover is finished and logged, and the ownership of the second object is as before

## MODIFIED Requirements

### Requirement: A refused object writes nothing
Before its first write an apply MUST send every object as a server-side dry run. When the API server refuses one and no takeover answers that, the reconcile MUST write no object, MUST NOT record the apply and MUST name every refused object. An object that cannot be judged alone MUST NOT stop the apply: a kind the apply defines, a namespace it creates, a webhook without dry run, a missing right where it holds RBAC objects.

#### Scenario: One bad object
- **WHEN** one object of a render is invalid
- **THEN** no other object is changed

### Requirement: The forced recreate of every other kind is unchanged
The apply MUST take, beside `force`, an option that allows the deletion of data, and the option MUST be off at its zero value. When `force` is true and the option is off, the apply MUST NOT delete a PersistentVolumeClaim of the core API group. The forced recreate of every other kind MUST delete and recreate as before, with the precondition of the requirement "A forced recreate deletes exactly the object that was read". An object that a takeover answers is not recreated.

#### Scenario: Another kind is recreated as before
- **GIVEN** a live immutable ConfigMap and a resource set that changes its data
- **WHEN** the set is applied with `force` true and the data option off
- **THEN** the apply succeeds and the ConfigMap has a new UID and the new data

### Requirement: No answer writes nothing
When a dry run or the read of a live object gets no verdict (a server error, a throttle, a conflict, a timeout, a broken connection), the reconcile MUST write no object and MUST be retried as a transient failure. A server error for a list entry that the controller can take over, or that another program holds, is a refusal and no missing verdict, except in a render that brings a webhook. What the apply itself refuses before it writes MUST be asked before anything is removed, patched or deleted.

#### Scenario: A webhook is down
- **GIVEN** a render that brings no webhook
- **WHEN** the dry run of one object answers with a server error
- **THEN** no key is removed and no Job is deleted

#### Scenario: The app that brings the webhook
- **GIVEN** a render that holds a webhook configuration, an APIService or a definition with a conversion webhook
- **WHEN** the dry run of an object answers with a server error
- **THEN** the objects are applied one after the other, each with its own removal or deletion right before it, and only those the webhook refuses fail
