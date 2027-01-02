## MODIFIED Requirements

### Requirement: Events emitted on successful apply
The controller MUST emit a `Normal` event when apply succeeds. The note SHALL also name each object with the fields that `opmodel.dev/unmanaged-fields` names and whose value is not the one of the render.

#### Scenario: Apply success event
- **GIVEN** a ModuleRelease whose reconcile reaches Phase 5 and applies resources
- **WHEN** apply completes successfully
- **THEN** a `Normal` event with reason `Applied` is emitted
- **AND** the event message includes the count of created/updated/unchanged resources

#### Scenario: A field was left alone
- **WHEN** a new version is applied over a Deployment that names `.spec.replicas` and has another count
- **THEN** the note names the Deployment and `.spec.replicas`, and no value

## ADDED Requirements

### Requirement: A line that names no field gives a warning
The controller SHALL emit a `Warning` event `UnmanagedFieldNotFound` that names the object and each line of its `opmodel.dev/unmanaged-fields` that names no field: when it applied the object, when it looked at it after a render (also of a ModulePackage that is not compared), and with `Report` or `Undo` when an edit brought such a line. The reconcile SHALL go on as if the line were not there. A periodic comparison without a render emits none.

#### Scenario: Two objects in one look
- **WHEN** two objects of the app each hold such a line
- **THEN** one event names both

#### Scenario: A position in place of a name
- **WHEN** the annotation holds `.spec.template.spec.containers[0].image` and a new version is applied
- **THEN** there is a `Warning` event `UnmanagedFieldNotFound` that names the Deployment and the line
- **AND** the instance is `Ready` and the image is the one of the new version

### Requirement: An annotation of a component warns only when no object has the field
A module sets the annotation on a component, and each object of the component gets it. A line that the render sets SHALL give no warning when it names a field of another object of the same component whose render has the line too.

#### Scenario: The replicas of a component with a Service
- **GIVEN** a component with a Deployment and a Service, whose annotation names `.spec.replicas`
- **WHEN** it is applied
- **THEN** no `UnmanagedFieldNotFound` names the Service

#### Scenario: A typing error in the module
- **WHEN** the annotation of the component names `.spec.replica`
- **THEN** the warning names the objects that carry it
