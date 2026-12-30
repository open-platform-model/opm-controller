## MODIFIED Requirements

### Requirement: The LeftBehind event type depends on why objects were left
The `LeftBehind` event type MUST be `Normal` when every object left is a Namespace or a CustomResourceDefinition that OPM never deletes, or is marked to stay with `opmodel.dev/keep`, and `Warning` when at least one object was left because it is not managed by OPM, belongs to another instance or is adopted by another instance.

#### Scenario: Only a Namespace left on deletion
- **GIVEN** a ModuleInstance being deleted whose inventory holds a core Namespace and a Deployment of its own
- **WHEN** the deletion cleanup completes
- **THEN** a `Normal` event with reason `LeftBehind` and action `Delete` is emitted, naming the Namespace

#### Scenario: Only a marked object left
- **GIVEN** an instance whose prune or deletion cleanup left one marked ConfigMap
- **WHEN** the reconcile completes
- **THEN** a `Normal` event with reason `LeftBehind` is emitted, with the text `<Kind>/<namespace>/<name> is marked with opmodel.dev/keep; left in place`

#### Scenario: A marked object and an object of another instance left
- **GIVEN** an instance whose prune left a marked ConfigMap and a ConfigMap of another instance
- **WHEN** the reconcile completes
- **THEN** one `Warning` event with reason `LeftBehind` is emitted that names both, the ConfigMap of the other instance first
