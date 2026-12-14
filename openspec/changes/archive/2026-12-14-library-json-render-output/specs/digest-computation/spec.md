## RENAMED Requirements

- FROM: `### Requirement: The render digest is computed from the exported JSON after the rendered CUE values are dropped`
- TO: `### Requirement: The render digest is computed from the exported JSON`

## MODIFIED Requirements

### Requirement: The render digest is computed from the exported JSON
The render digest the reconcilers record (`lastAttemptedRenderDigest`, `lastAppliedRenderDigest` and history entries) MUST be `RenderDigest` from the library's `opm/k8s/inventory` over the render's one `object.Export`. It MUST be computed from the JSON that the kernel made when it rendered, which that export carries unchanged. Source: enhancement 0012 ("Labels are stamped by the CUE render; the shared render digest ignores the runtime-name label value").

#### Scenario: Order-independent
- **WHEN** the same resources are rendered in a different order
- **THEN** the recorded render digest is identical

#### Scenario: Content sensitivity
- **WHEN** a resource's name, spec or any label other than the managed-by label changes
- **THEN** the recorded render digest differs
