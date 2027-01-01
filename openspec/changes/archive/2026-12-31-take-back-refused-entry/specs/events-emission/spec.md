## ADDED Requirements

### Requirement: A FieldsTakenBack event names what an apply took back
When an apply took over list entries that another program owned, the controller MUST emit one Normal event with the reason `FieldsTakenBack` and the action `Apply` on the ModuleInstance or the ModulePackage. It MUST name each object, each field and the program that owned it. It MUST be emitted as soon as something was taken, also when the apply then fails.

#### Scenario: A port taken back
- **WHEN** an apply took port 8080 of the container `web` over from `kubectl edit`
- **THEN** one event `FieldsTakenBack` names `Deployment shop/web`, `.spec.template.spec.containers[name="web"].ports[containerPort=8080,protocol="TCP"]` and `kubectl-edit`

#### Scenario: Two objects
- **WHEN** an apply took back an entry of a Deployment and one of a Service
- **THEN** one event names both

#### Scenario: Nothing taken
- **WHEN** an apply took nothing back
- **THEN** no such event is emitted

#### Scenario: Refused afterwards
- **WHEN** the API server refuses the object for another reason after the takeover
- **THEN** the event is emitted all the same

### Requirement: A FieldsTakenBack event that is too long says how much it leaves out
When the text is longer than an event note may be, it MUST end after a whole object with the number of the others. When the first object alone is longer, its text MUST end after a whole field with the number of the others.

#### Scenario: Many fields of one object
- **WHEN** an apply took back twelve variables of a Deployment and a port of a Service
- **THEN** the event ends with the number of the fields and of the objects that it does not name
