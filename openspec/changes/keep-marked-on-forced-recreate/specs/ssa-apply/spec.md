## ADDED Requirements

### Requirement: A forced recreate leaves a marked object in place
An apply with `force` MUST NOT delete an object to create it again when the live object or the rendered one is marked with `opmodel.dev/keep`: the annotation is there and is not `false`. When the check before the first write learns that the API server refuses the update of such an object, the apply MUST be refused there, so no object is applied, created or deleted. This holds for every kind except a batch/v1 Job, for a ModuleInstance and a ModulePackage, and whatever `spec.dataPolicy` says.

#### Scenario: The object in the cluster is marked
- **GIVEN** an own live ConfigMap that is immutable and that a user marked `true`, and a render that changes its data and changes a second ConfigMap
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true`
- **THEN** the marked ConfigMap has the same UID and its old data, and the second one is unchanged

#### Scenario: Only the new version brings the mark
- **GIVEN** an own live ConfigMap that is immutable and has no mark, and a render that sets the mark on it and changes its data
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true`
- **THEN** the ConfigMap has the same UID and its old data

#### Scenario: A marked claim although data may be deleted
- **GIVEN** a live claim that is marked `true`, and a render that changes its `storageClassName`
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true` and `spec.dataPolicy: Delete`
- **THEN** the claim has the same UID, and nothing of the render is applied

#### Scenario: An update that is accepted
- **GIVEN** a live marked ConfigMap that is not immutable, and a render that changes its data
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true`
- **THEN** the ConfigMap has the new data and the same UID

#### Scenario: The conflict is resolved
- **GIVEN** an apply that was refused for a marked object
- **WHEN** the mark is set to `false`, or the change is taken back
- **THEN** the next reconcile applies the render and `Ready` is `True`

#### Scenario: Another program holds a list entry of a marked object
- **GIVEN** a Deployment marked `true` whose port `some-ui` changed, and a render with another port
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true`
- **THEN** the Deployment has the same UID, nothing is taken over or written, and the message names the mark, `some-ui` and the port

#### Scenario: kubectl changed a port of a marked object
- **GIVEN** a Deployment marked `true` whose port was changed with `kubectl`
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true`
- **THEN** the Deployment has the port of the render, the same UID and the mark

### Requirement: The refusal of a marked object names it
When an apply is refused for a marked object, `Ready` MUST be `False` with the reason `ApplyFailed`, not stalled, and be retried as every refused apply is. The message and the `Warning` event with the same reason MUST name the kind, the namespace and the name of every such object, the annotation `opmodel.dev/keep`, and the answer of the API server. When the value of the mark is neither `true` nor `false`, the message MUST name the value.

#### Scenario: The message
- **WHEN** a forced apply is refused for one marked ConfigMap
- **THEN** the message holds `ConfigMap <namespace>/<name>: it is marked with opmodel.dev/keep, so it is not deleted and created again` and the answer of the API server

#### Scenario: A mark with a typing error
- **GIVEN** a live immutable ConfigMap whose annotation `opmodel.dev/keep` is `ture`
- **WHEN** a forced apply would delete it
- **THEN** the ConfigMap has the same UID, and the message names the value `ture`

### Requirement: The resource manager refuses to delete a marked object
The resource manager MUST refuse on its own to delete an object during an apply when the live object it is handed is marked, or when the rendered object of the same group, kind, namespace and name is, so that an object that could not be judged before the first write, or was marked after it, is still kept. The apply MUST then fail with an error that names the object and the mark.

#### Scenario: The mark is set after the check
- **GIVEN** a forced apply that passed the check of an unmarked immutable ConfigMap
- **WHEN** the ConfigMap is marked before the staged apply reaches it
- **THEN** no delete is sent for it, and the apply fails with an error that names it

#### Scenario: An object that could not be judged
- **GIVEN** an app that brings RBAC objects, and an account that may not send the dry run of a marked object before they are applied
- **WHEN** the forced apply reaches the object and the API server refuses its update
- **THEN** no delete is sent for it, and the reconcile reports `ApplyFailed`

## MODIFIED Requirements

### Requirement: A claim is recreated when data deletion is allowed
The apply MUST take, beside `force`, an option that allows the deletion of data, and the option MUST be off at its zero value. When the option is on, a forced recreate MUST delete and recreate a claim as it does any other object. A claim that is marked with `opmodel.dev/keep` is the exception (requirement "A forced recreate leaves a marked object in place").

#### Scenario: The claim is recreated when data deletion is allowed
- **GIVEN** the same claim and resource set
- **WHEN** the set is applied with `force` true and the data option on
- **THEN** the apply succeeds and the claim has a new UID and the new `storageClassName`

### Requirement: The forced recreate of every other kind is unchanged
The apply MUST take, beside `force`, an option that allows the deletion of data, and the option MUST be off at its zero value. When `force` is true and the option is off, the apply MUST NOT delete a PersistentVolumeClaim of the core API group. The forced recreate of every other kind MUST delete and recreate an unmarked object as before, with the UID precondition. An object that a takeover answers is not recreated.

#### Scenario: Another kind is recreated as before
- **GIVEN** a live immutable ConfigMap and a resource set that changes its data
- **WHEN** the set is applied with `force` true and the data option off
- **THEN** the apply succeeds and the ConfigMap has a new UID and the new data

### Requirement: A refusal names the other program that owns the entry
When a program other than `kubectl` and OPM owns the entry in the way, or a field in it, the refusal MUST stay, and its message MUST name the program and the field. That holds also for an internal error; in a render that brings a webhook, and in which nothing has to be taken over, such an object fails alone. The field MUST have the form in which Kubernetes prints it in a conflict. With `spec.rollout.forceConflicts` an unmarked object that is refused as invalid is deleted and created again.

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
