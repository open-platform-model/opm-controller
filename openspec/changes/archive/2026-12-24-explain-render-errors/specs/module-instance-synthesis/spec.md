## REMOVED Requirements

### Requirement: An unset required config value is refused by instance synthesis and the controller adds no check
**Reason**: The message of a refused synthesis is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: The refusal message has a fixed form with one finding per unset required value
**Reason**: The message of a refused synthesis is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: A value a component reads is named like a value no component reads
**Reason**: The message of a refused synthesis is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: The controller words the findings from the kernel typed error tree
**Reason**: The message of a refused synthesis is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: A ModuleInstance with an unset required value reports RenderFailed and Stalled
**Reason**: The message of a refused synthesis is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: A values failure message carries every finding while it fits the condition limit
**Reason**: The message of a refused synthesis is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: The event carries the text of the values failure
**Reason**: The message of a refused synthesis is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: A registry fetch failure during synthesis keeps its own text
**Reason**: The message of a refused synthesis is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: A finding caused by a value in spec.values names its position
**Reason**: The message of a refused synthesis is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: The wording of a values failure does not change how it is classified
**Reason**: The message of a refused synthesis is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

## MODIFIED Requirements

### Requirement: End-to-end release scenarios

The synthesis flow MUST behave predictably across the common user-facing scenarios.

#### Scenario: Happy path
- **WHEN** a user creates a `ModuleRelease` CR with valid `spec.module.path` and `spec.module.version`
- **THEN** the controller synthesizes the `#ModuleRelease` CUE package, CUE resolves the module from the OCI registry, evaluation produces concrete `components`, the render pipeline generates Kubernetes resources, resources are applied via SSA, and `status.conditions` reports `Ready=True`

#### Scenario: Module not found in registry
- **WHEN** a user creates a `ModuleRelease` CR with a `spec.module.path` that does not exist in the registry
- **THEN** acquisition fails with a registry fetch failure of kind not found, `status.conditions` reports `Ready=False` with reason `ResolutionFailed` and no `Stalled` condition, and the controller retries on the exponential backoff capped at 5 minutes until the path resolves or the CR changes

#### Scenario: Invalid values
- **WHEN** a user creates a `ModuleRelease` CR with values that conflict with `#config`
- **THEN** the controller acquires the module, the values are refused against the module's `#config` with a message that names each field under `spec.values`, and `status.conditions` reports `Ready=False` with reason `RenderFailed` and `Stalled=True`

#### Scenario: Version upgrade
- **WHEN** a user updates `spec.module.version` on an existing `ModuleRelease` CR
- **THEN** the controller detects the CR change, re-synthesizes the package with the new version, CUE resolves the new version from the registry, new resources are rendered and applied, and previous resources no longer in the inventory are pruned when `prune: true`

## ADDED Requirements

### Requirement: Synthesis refuses an unset required value and the controller adds no check
A ModuleInstance whose `spec.values` leave a required `#config` value unset SHALL be refused by instance synthesis, whether or not a component reads the value and whether or not `spec.values` is present. The controller SHALL NOT run a check of its own for this state.

#### Scenario: No spec.values at all

- **WHEN** a module declares `#config: note: string` with no default and a ModuleInstance of it has no `spec.values`
- **THEN** the ModuleInstance reports `Ready=False` and `Stalled=True` with reason `RenderFailed`, and the message names `spec.values.note`

#### Scenario: The value is set

- **WHEN** the ModuleInstance sets every required value
- **THEN** the instance is synthesized

### Requirement: A synthesis failure is one line per problem, in the user's fields
The message on `Ready` SHALL hold one line for each finding of the library, the first problem on the first line, with a path under `values` written as `spec.values` and the instance name as `metadata.name`. It SHALL NOT hold a position in `spec.values`; a line MAY end with one position in a module. Findings left out SHALL be counted on a last line, at the library's limit and at the limits of a condition and an event.

#### Scenario: A misspelt field

- **WHEN** a ModuleInstance sets `mesage` and the module declares `message`
- **THEN** the message is `spec.values.mesage: the module has no field "mesage", did you mean "message"?`

#### Scenario: Two unset values

- **WHEN** two required values are unset
- **THEN** each has its own line that starts with its field

#### Scenario: More findings than fit

- **WHEN** the findings pass a limit
- **THEN** whole lines are kept from the first and the last line counts the rest

### Requirement: A secret value is never part of what the controller says
No condition, history entry, event or log line of the controller up to verbosity 5 SHALL hold the text of a kernel error of a render. A failed registry request MAY be logged, at debug level, with the registry's answer.

#### Scenario: A secret given in the wrong form

- **WHEN** a ModuleInstance or a ModulePackage gives a `#Secret` field a value the module refuses
- **THEN** the value is in no status, event or log line

### Requirement: The wording of a synthesis failure does not change how it is classified
A values failure SHALL report reason `RenderFailed` with `Stalled=True`, and a registry fetch failure during synthesis SHALL report `ResolutionFailed` without `Stalled` and retry on the backoff.

#### Scenario: A registry fetch failure during synthesis keeps its class

- **WHEN** instance synthesis fails with a registry fetch failure
- **THEN** the ModuleInstance reports `Ready=False` with reason `ResolutionFailed`, no `Stalled` condition, and retries on the exponential backoff
