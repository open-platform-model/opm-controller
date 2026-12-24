## ADDED Requirements

### Requirement: Objects left because prune is off are named
When an apply drops objects from the inventory while `spec.prune` is not true, the controller SHALL record one `Normal` event with reason `LeftBehind` that names them, at most ten and a count of the rest.

#### Scenario: An object leaves the render with prune off
- **WHEN** a render no longer holds an object of the inventory and prune is off
- **THEN** the object is not deleted and one event names it as one that may still be in the cluster
