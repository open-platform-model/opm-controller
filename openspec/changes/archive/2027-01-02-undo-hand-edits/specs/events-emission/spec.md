## ADDED Requirements

### Requirement: An event names what was put back
For each object that the controller puts back, it SHALL emit one Normal event with the reason `DriftUndone` on the ModuleInstance, related to that object. The note SHALL name the object, each field in the form in which Kubernetes prints it in a conflict, and the program that changed it where Kubernetes records one. The note MUST NOT contain a value, because it can be a password. When nothing was put back, no such event is emitted.

#### Scenario: The event of a scaled Deployment
- **WHEN** a Deployment `shop` in the namespace `shop` that was scaled with `kubectl` is put back
- **THEN** the note names `Deployment shop/shop`, `.spec.replicas` and `kubectl`

#### Scenario: A Secret was edited
- **WHEN** the value of a key of a Secret is put back
- **THEN** the note names the key and holds neither the value of the edit nor the one of the module

#### Scenario: Two edits one after the other give two events
- **WHEN** one field of an object is put back, and another field of the same object a moment later
- **THEN** both fields are found in events
