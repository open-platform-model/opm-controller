## ADDED Requirements

### Requirement: A failed render sets ModuleResolved to Unknown
A ModuleInstance reconcile whose render fails or times out MUST set `ModuleResolved=Unknown` with the same reason as `Ready` and a message that names the version in `spec.module.version`, also when the instance had no `ModuleResolved` before. A render that succeeds MUST set `ModuleResolved=True`. Both messages MUST name the module in the CUE form.

#### Scenario: A failed render after an upgrade
- **GIVEN** an instance whose render of `v1.1.0` succeeded, with `ModuleResolved=True`
- **WHEN** `spec.module.version` is set to `v1.0.6` and that render fails with a stalled render error
- **THEN** `ModuleResolved` is `Unknown` with the reason of `Ready`, and its message names `v1.0.6` and not `v1.1.0`

#### Scenario: A failed first render
- **WHEN** the first reconcile of an instance fails to render
- **THEN** `ModuleResolved` is `Unknown` with the reason of `Ready`

#### Scenario: A render timeout
- **WHEN** the render of an instance does not finish within the render timeout
- **THEN** `ModuleResolved` is `Unknown` with reason `RenderTimedOut`, and its message names the version in the spec

#### Scenario: A render that succeeds
- **WHEN** the render of an instance at path `opmodel.dev/test` and version `v0.1.0` succeeds
- **THEN** `ModuleResolved` is `True` with the message `module resolved: opmodel.dev/test@v0.1.0`
