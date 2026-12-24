## MODIFIED Requirements

### Requirement: Events emitted when an apply is refused by ownership
The controller MUST emit one `Warning` event with reason `ApplyRefused` and action `Apply` when the apply verdict refuses a reconcile. The event MUST state the count of refused objects and MUST carry, for each, the library's refusal message, owners named (at most ten objects, and fewer when the messages would take the event past 1024 characters; then the number of the rest). The event text MUST NOT carry an enhancement reference. No `Applied` event is emitted by that reconcile.

#### Scenario: A refused apply
- **GIVEN** a ModuleInstance whose render names two live objects that belong to another instance
- **WHEN** the controller reconciles
- **THEN** one `Warning` event with reason `ApplyRefused` and action `Apply` is emitted
- **AND** its message states two objects and contains the library's message for each

### Requirement: The LeftBehind message states the count and the library messages
The `LeftBehind` event MUST state the count and MUST carry, for each object, the message the library words for the skip, with owners named (at most ten objects, and fewer when the messages would take the event past 1024 characters; then the number of the rest), with the objects left for an ownership reason first. The event text MUST NOT carry an enhancement reference.

#### Scenario: A Namespace and an adopted object left on deletion
- **GIVEN** a ModuleInstance being deleted whose inventory holds a core Namespace and a ConfigMap annotated for another instance
- **WHEN** the deletion cleanup completes
- **THEN** a `Warning` event with reason `LeftBehind` and action `Delete` is emitted, naming both objects, the ConfigMap first

### Requirement: The AdoptedElsewhere event states the count and the library messages
The `AdoptedElsewhere` event MUST state the count and MUST carry the library's message for each object, with owners named, within the limits of the `ApplyRefused` event. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: A second object is let go
- **GIVEN** the instance above, and a second rendered object that a user annotates for another instance
- **WHEN** a reconcile renders
- **THEN** one `AdoptedElsewhere` event is emitted that states two objects
