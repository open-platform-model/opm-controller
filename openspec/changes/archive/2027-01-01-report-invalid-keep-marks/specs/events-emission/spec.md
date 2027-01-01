## ADDED Requirements

### Requirement: An InvalidMark event is emitted when a keep mark has a value that is not allowed
The controller MUST emit one `Warning` event with reason `InvalidMark` on a ModuleInstance or ModulePackage for each apply that writes, each prune and each deletion cleanup that meets objects whose annotation `opmodel.dev/keep` is neither `true` nor `false`. The action MUST be `Apply`, `Prune` or `Delete`. One event MUST name all such objects of that phase.

#### Scenario: A wrong value at an apply
- **GIVEN** a ModuleInstance whose ConfigMap `media/settings` a user marked with the value `ture`
- **WHEN** a changed render is applied
- **THEN** one `Warning` event with reason `InvalidMark` and action `Apply` names `ConfigMap/media/settings` and `"ture"`

#### Scenario: A wrong value at a prune
- **GIVEN** an instance with `spec.prune: true` and an object marked with the value `ture`
- **WHEN** a new render no longer has the object
- **THEN** the object stays, and one `InvalidMark` event with action `Prune` names it, beside the `LeftBehind` event

#### Scenario: A wrong value at a delete
- **GIVEN** an instance with `spec.prune: true` and an object marked with the value `ture`
- **WHEN** the instance is deleted
- **THEN** the object stays, the instance is gone, and one `InvalidMark` event with action `Delete` names the object

#### Scenario: A marked claim with a wrong value
- **GIVEN** an instance with `spec.prune: true` and a PersistentVolumeClaim marked with the value `ture`
- **WHEN** the instance is deleted, with `spec.dataPolicy` `Keep` or `Delete`
- **THEN** the claim stays, and the `InvalidMark` event names it

### Requirement: The value after the apply decides about the InvalidMark event
At an apply the controller MUST judge the value that the object has afterwards, as the check before the first write shows it. When that one is allowed or missing and the rendered value is not allowed, it MUST name the rendered value as one in the module. A value that the apply corrects or takes away gives no event, unless the check got no answer about the object.

#### Scenario: The render corrects the value
- **GIVEN** an object whose value `ture` came from an earlier render, and a new render that sets `true`
- **WHEN** the render is applied
- **THEN** no `InvalidMark` event is emitted

#### Scenario: A wrong value in the module under a mark set by hand
- **GIVEN** an object that a user marked `true` by hand, and a render that sets `False`
- **WHEN** the render is applied
- **THEN** the annotation is still `true`, and the `InvalidMark` event says that the object has `"False"` in the module

#### Scenario: A wrong value in the cluster and in the module
- **GIVEN** an object that a user marked `ture` by hand, and a render that sets `False`
- **WHEN** the render is applied
- **THEN** the `InvalidMark` event names the object once, with `"ture"`

#### Scenario: The render takes its own wrong value away
- **GIVEN** an object whose value `ture` came from an earlier render, and a new render without the annotation
- **WHEN** the new render is applied
- **THEN** no `InvalidMark` event is emitted

#### Scenario: The apply takes a list entry over
- **GIVEN** an object with the value `ture` set by hand and a port changed with `kubectl`
- **WHEN** the render is applied
- **THEN** one `InvalidMark` event names the object, beside the `FieldsTakenBack` event

#### Scenario: The render brings the wrong value
- **GIVEN** a render that sets the value `ture` on an object that does not exist yet
- **WHEN** the render is applied
- **THEN** an `InvalidMark` event names the object

### Requirement: A wrong keep mark stops nothing
A value that is not allowed MUST NOT change `Ready`, the outcome of the reconcile or the release of the finalizer. The controller MUST NOT emit an `InvalidMark` event for a reconcile that applies, prunes and deletes nothing, or for an apply that was refused before its first write.

#### Scenario: An instance at rest
- **GIVEN** a Ready instance with an object whose mark has the value `ture`
- **WHEN** a reconcile without a change runs
- **THEN** no `InvalidMark` event is emitted, and `Ready` stays `True`

#### Scenario: A write that fails afterwards
- **GIVEN** an object whose mark has the value `ture` and an apply whose check passed
- **WHEN** the write then fails
- **THEN** the `InvalidMark` event is emitted beside the `ApplyFailed` event

#### Scenario: A refused forced recreate
- **GIVEN** an instance with `spec.rollout.forceConflicts: true` and an object marked with the value `ture`
- **WHEN** the API server refuses its update as immutable
- **THEN** the message of `ApplyFailed` names the value and the two allowed ones, and no `InvalidMark` event is emitted

### Requirement: The InvalidMark message names objects, values and the allowed ones
The message MUST state the count, MUST name each object with its value in quotes, and MUST name `true` and `false`. It MUST name at most ten objects and then the number of the rest, MUST cut a value after 40 characters, MUST stay on one line, and MUST fit an event. It MUST say that an object is kept until the value is corrected only of an object that has the value in the cluster.

#### Scenario: One object
- **WHEN** one Cluster `shop/shop-db` has the value `ture`
- **THEN** the message is `The annotation opmodel.dev/keep has a value that is not allowed on 1 object(s): Cluster/shop/shop-db has "ture". Allowed are "true" and "false". Each object is kept until it is corrected.`

#### Scenario: One object with the value in the module only
- **WHEN** the module writes `False` on the Cluster `shop/shop-db`, which has `true` in the cluster
- **THEN** the message is `The annotation opmodel.dev/keep has a value that is not allowed on 1 object(s): Cluster/shop/shop-db has "False" in the module. Allowed are "true" and "false".`

#### Scenario: Values in the cluster and in the module
- **WHEN** one object has a wrong value in the cluster and another one only in the module
- **THEN** the message ends with `Each object with such a value in the cluster is kept until it is corrected.`

#### Scenario: Twelve objects
- **WHEN** twelve objects have a wrong value
- **THEN** the message states 12, names at most ten and gives the number of the rest

#### Scenario: A very long value
- **WHEN** the value has 5000 characters, with line breaks among them
- **THEN** the message shows its first 40 characters on one line, says that it is cut, and still names the allowed values
