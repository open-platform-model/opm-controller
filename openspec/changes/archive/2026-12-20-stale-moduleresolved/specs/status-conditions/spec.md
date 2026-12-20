## ADDED Requirements

### Requirement: The module reference of ModuleResolved is in the CUE form
The `internal/status` package MUST form the module reference of the `ModuleResolved` message from the module path and version in the CUE form: the trailing major of the path (`@v<digits>`) MUST be replaced by the full version. A path with no major MUST be joined to the version with one at sign.

#### Scenario: A path that ends in its major
- **WHEN** the reference is formed from the path `opmodel.dev/modules/hello@v1` and the version `v1.0.6`
- **THEN** the reference is `opmodel.dev/modules/hello@v1.0.6`

#### Scenario: A path with no major
- **WHEN** the reference is formed from the path `opmodel.dev/test` and the version `v0.2.0`
- **THEN** the reference is `opmodel.dev/test@v0.2.0`

### Requirement: A helper sets ModuleResolved to Unknown
The `internal/status` package MUST provide a helper that sets `ModuleResolved=Unknown` with a reason that the caller gives and a message that names the module reference. The message MUST NOT say that the module failed to resolve. The helper MUST touch no other condition.

#### Scenario: Unknown after True
- **WHEN** the helper is called with reason `RenderFailed` and the reference `opmodel.dev/test@v0.2.0` on an object whose `ModuleResolved` is `True`
- **THEN** `ModuleResolved` is `Unknown` with reason `RenderFailed`, and its message names `opmodel.dev/test@v0.2.0`
