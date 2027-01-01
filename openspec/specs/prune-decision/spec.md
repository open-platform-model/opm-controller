# prune-decision Specification

## Purpose

Defines what decides whether the controller deletes the objects of a ModuleInstance or a ModulePackage: `spec.prune`, the annotation `opmodel.dev/prune` on its namespace, and a launch parameter.

## Requirements

### Requirement: What decides whether objects are deleted
Whether the controller deletes objects of a ModuleInstance or a ModulePackage MUST be decided from `spec.prune`, from the annotation `opmodel.dev/prune` on the Namespace the record is in, and from the launch parameter `--default-prune`, by the table of the scenario "The table". It MUST be the same answer for a deletion and for what a new render no longer holds. Where another requirement speaks of `spec.prune` as true, or of prune as enabled, on, off or disabled, it means this answer.

#### Scenario: The table
- **WHEN** the controller decides for an object with these settings
- **THEN** the answer and what decided it are:

| `spec.prune` | annotation | `--default-prune` | deletes | decided by |
| --- | --- | --- | --- | --- |
| `false` | any or none | any | no | `Spec` |
| `true` | `"false"` or a value that is not allowed | any | no | `Namespace` |
| `true` | `"true"` or none | any | yes | `Spec` |
| not set | `"false"` or a value that is not allowed | any | no | `Namespace` |
| not set | `"true"` | any | yes | `Namespace` |
| not set | none | `true` | yes | `Default` |
| not set | none | `false` | no | `Default` |

#### Scenario: A deleted record in a protected namespace
- **GIVEN** an instance with `spec.prune: true` in a namespace with `opmodel.dev/prune: "false"`
- **WHEN** it is deleted
- **THEN** its record goes and all of its objects stay

#### Scenario: An object that leaves the render
- **GIVEN** an app without `spec.prune` in a namespace with `opmodel.dev/prune: "true"`
- **WHEN** a new version no longer holds one of its ConfigMaps
- **THEN** the ConfigMap is deleted

#### Scenario: The namespace into which a package installs
- **GIVEN** a package with `spec.prune: true` in `flux-system` that installs into `shop`
- **WHEN** `shop` has `opmodel.dev/prune: "false"` and the package is deleted
- **THEN** its objects are deleted

#### Scenario: What is never deleted stays so
- **WHEN** the answer is yes and the inventory holds a Namespace, a CustomResourceDefinition and a PersistentVolumeClaim, without `spec.dataPolicy`
- **THEN** the three stay

### Requirement: The annotation is read from the cluster before a deletion
Before the controller deletes an object because its record is deleted, or because a render no longer holds it, it MUST read the annotation from the API server and not from a copy in memory, in the same reconcile. When the Namespace cannot be read and `spec.prune` is not `false`, it MUST delete nothing, keep the finalizer and the inventory, and try again. A Namespace that does not exist has no annotation.

#### Scenario: The copy in memory is old
- **GIVEN** a copy in memory that does not hold the annotation `"false"` yet
- **WHEN** an instance with `spec.prune: true` is deleted
- **THEN** its objects stay

#### Scenario: The read fails on a deletion
- **WHEN** the read of the Namespace fails with a server error while an instance is being deleted
- **THEN** no object is deleted, the record stays with its finalizer, and the reconcile is retried

#### Scenario: The read fails after an apply
- **WHEN** the read fails after a new version was applied that no longer holds a ConfigMap
- **THEN** the ConfigMap stays in the cluster and in the inventory, and a later reconcile deletes it

#### Scenario: The app says no itself
- **WHEN** the read fails and `spec.prune` is `false`
- **THEN** the record is released without a deletion

### Requirement: A no during a deletion ends it
When the answer turns to no while a deletion waits for objects that are not gone, the next reconcile MUST delete nothing more and MUST release the record.

#### Scenario: The annotation is set while an object hangs
- **GIVEN** an instance being deleted that waits for an object with a finalizer
- **WHEN** `opmodel.dev/prune: "false"` is set on its namespace
- **THEN** the record goes, and an object whose delete was sent already, such as the one that hangs, still goes

#### Scenario: The annotation is set after a delete was refused
- **GIVEN** an instance being deleted, and a cluster that refused the delete of one object
- **WHEN** `opmodel.dev/prune: "false"` is set on its namespace
- **THEN** the record goes, and that object stays

### Requirement: Turning a yes on deletes nothing from before
When the annotation or the parameter turns the answer from no to yes, the controller MUST NOT delete an object that it left in the cluster before and no longer tracks.

#### Scenario: Leftovers of an earlier version
- **GIVEN** an app whose earlier version left a ConfigMap behind while the answer was no
- **WHEN** the answer turns to yes and the app is reconciled, and later deleted
- **THEN** the ConfigMap stays

### Requirement: The status reports the answer
The controller MUST write into `status.prune` of every ModuleInstance and ModulePackage it reconciles the answer (`value`), what decided it (`from`: `Spec`, `Namespace` or `Default`) and, only when the annotation has a value that is not allowed, a `message` that names the annotation, the value and the namespace. It MUST NOT read the field to decide. An instance with `spec.owner: cli` MUST NOT carry it.

#### Scenario: Nothing to do
- **WHEN** the controller skips the render, or nothing changed
- **THEN** `status.prune` is still written

#### Scenario: The annotation changes on a healthy app
- **WHEN** the annotation is set, changed or removed on the namespace of a Ready app
- **THEN** `status.prune` follows within seconds, and no object of the app is written

#### Scenario: A suspended app
- **WHEN** an app is suspended, by itself or by its namespace
- **THEN** `status.prune` is written and follows the annotation

#### Scenario: A wrong value
- **WHEN** the annotation of `shop` is `ture`
- **THEN** `value` is false, and `message` names `opmodel.dev/prune`, `ture` and `shop`, also when `spec.prune` is `false`

#### Scenario: Handed over to the cli
- **WHEN** an instance with `status.prune` gets `spec.owner: cli`
- **THEN** the field is removed

### Requirement: The default is a launch parameter
The controller MUST take the parameter `--default-prune`, a boolean that is `false` when it is not given, for both kinds.

#### Scenario: Not given
- **WHEN** the controller starts without the parameter, and no namespace has the annotation
- **THEN** every app is treated as by a controller that does not know either

#### Scenario: Given
- **WHEN** the controller runs with `--default-prune` and an app without `spec.prune` in a namespace without the annotation is deleted
- **THEN** its objects are deleted
