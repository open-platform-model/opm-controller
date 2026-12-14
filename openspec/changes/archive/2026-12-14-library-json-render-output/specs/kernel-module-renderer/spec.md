## REMOVED Requirements

### Requirement: The renderer adapts compiled objects to the library's object resources
**Reason**: Library 1.0.0-beta.12 has no object resource type. The kernel's compiled object carries the JSON of the rendered object and its provenance, and the library's export reads it directly.
**Migration**: The requirement "The renderer passes the kernel's compiled objects on unchanged" takes its place. The refusal of a render whose objects share one apply identity stays, and its two requirements are not changed.

## ADDED Requirements

### Requirement: The renderer passes the kernel's compiled objects on unchanged
The renderer SHALL put the compiled objects of the single-build render on its result as the kernel returned them, in the kernel's order, after first refusing a render whose compiled objects share one Kubernetes apply identity (apiVersion, kind, namespace and name). The compiled object is the kernel's own type, declared beside the render verb, and the controller SHALL NOT declare a type of its own for a rendered object.

#### Scenario: A compiled object reaches the result unchanged

- **WHEN** a kernel `Compiled` with JSON and provenance passes through the renderer's adapter
- **THEN** the result holds that same compiled object, with the same JSON, instance, component and transformer
- **AND** the renderer does not decode it: the result carries no inventory entry, and the reconciler's one `object.Export` is the only read of the JSON

#### Scenario: One compiled-output type

- **WHEN** the type of the rendered objects on the controller's render result is read
- **THEN** it SHALL be the type the kernel package declares, and the controller SHALL NOT declare a type of its own for it

#### Scenario: Distinct identities pass

- **WHEN** every compiled object has a distinct apiVersion, kind, namespace and name
- **THEN** the adapter succeeds and the result holds one compiled object per rendered object, in the kernel's order
