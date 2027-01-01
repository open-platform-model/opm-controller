## ADDED Requirements

### Requirement: A keep mark that the apply leaves is no drift
Drift detection MUST compare an object with what an apply would send. An `opmodel.dev/keep` that a user set by hand over another rendered value MUST NOT be drift, and neither MUST a rendered `false` that the live object lacks. Every other difference of the object MUST still be drift. For that comparison it MUST read an object once more only when its render has the annotation, and such a read that fails MUST count as a failed drift check.

#### Scenario: A mark set by hand
- **GIVEN** a Ready ModuleInstance whose module writes `false` on a ConfigMap that a user marked `true` by hand
- **WHEN** a reconcile without a change runs
- **THEN** `Drifted` is not `True`

#### Scenario: A wrong value of the module
- **GIVEN** a Ready ModuleInstance whose module writes `False` on a ConfigMap that a user marked `true` by hand
- **WHEN** a reconcile without a change runs
- **THEN** `Drifted` is not `True`

#### Scenario: The mark of the module is taken off by hand
- **GIVEN** a Ready ModuleInstance whose module writes `true` on a ConfigMap, and a user who then took the annotation off
- **WHEN** a reconcile without a change runs
- **THEN** `Drifted` is `True`

#### Scenario: Another change of the same object
- **GIVEN** a ConfigMap that a user marked `true` by hand over the `false` of the module, with a changed key in its data too
- **WHEN** a reconcile without a change runs
- **THEN** `Drifted` is `True` and names the ConfigMap

## MODIFIED Requirements

### Requirement: The read the verdict needs is the one read per object before the dry-run
As in requirement "An object adopted by another instance is neither drift nor restored": The read the verdict needs MUST be the one read made per object before the dry-run, so a reconcile that renders sends no more requests per object than before. Only an object whose render sets `opmodel.dev/keep` is read once more before its dry run, and only an object whose dry run is refused once more after it.
**Source**: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: One read per object
- **GIVEN** a ModuleInstance with ten rendered objects and unchanged digests
- **WHEN** a reconcile renders
- **THEN** the controller sends one GET of its own per object before the dry-run, as before this requirement
