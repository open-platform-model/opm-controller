## MODIFIED Requirements

### Requirement: The controller takes the Kubernetes object code from the library and declares no copy
The controller SHALL take the reading of the kernel's compiled output into unstructured objects and the duplicate-identity check from the library's Kubernetes tier (`opm/k8s/object` and `opm/k8s/labels`). The controller SHALL declare no type, constant or function of its own for any of them and no alias to them. Source: enhancement 0012 ("The Kubernetes runtime decisions live in a fenced tier, `opm/k8s`, beside the kernel and inside the library module").

#### Scenario: No local copy

- **WHEN** the controller's Go source is searched for the package `pkg/core`, a `Resource` type wrapping a rendered object with instance, component and transformer provenance, or a declaration of the `app.kubernetes.io/managed-by` or `module-instance.opmodel.dev/uuid` label key
- **THEN** none is found; every reader imports `opm/k8s/object` or `opm/k8s/labels`

### Requirement: The reconciler exports a render once and takes the digest, the objects and the entries from it
The reconciler SHALL convert a render's compiled objects with one call to the library's `object.Export`, which reads each object from the JSON that the kernel made. It SHALL take the render digest, the unstructured objects it applies and the inventory entries from that one result, inside the render slot, and SHALL drop the compiled objects from the render result as soon as the export returns. No other code path SHALL export a rendered object.

#### Scenario: Digest and apply objects from one export

- **WHEN** a render of N objects is converted for apply
- **THEN** the render digest equals the library's `inventory.RenderDigest` over `object.Export` of the same compiled objects, and the N apply objects are that export's `Exported.Object` values in input order

#### Scenario: Inventory entries from the same export

- **WHEN** a render of N objects is converted for apply
- **THEN** the conversion carries N inventory entries, one per `Exported.Object` in input order, and the render result carries none

### Requirement: A failure of the export is reported by the conversion
The kernel exports each rendered output to JSON when it renders. An output that will not export SHALL fail the render itself, as a transform error of the kernel, and SHALL be a render failure (`RenderFailed`). A failure of the library's `object.Export` to read an object from the kernel's JSON SHALL be reported by the conversion as an apply failure named "converting resources", with the component and the transformer that rendered the object.

#### Scenario: Export failure keeps its reason

- **WHEN** a render fails with the kernel's transform error for an output that will not export to JSON
- **THEN** the failure has the reason `RenderFailed`

#### Scenario: Decode failure keeps its reason

- **WHEN** the JSON of one compiled object does not decode to an object
- **THEN** the conversion fails with reason `ApplyFailed` and a message that begins "converting resources" and names the component and the transformer of that object, and the rendered resources are dropped
