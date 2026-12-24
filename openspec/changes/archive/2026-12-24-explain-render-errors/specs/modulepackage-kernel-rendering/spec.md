## REMOVED Requirements

### Requirement: A ModulePackage that leaves a required config value unset is refused when it loads
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: A package value default that does not unify with the config default is refused
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: The refusal of an unset required value is a package load failure, not retried on the registry backoff
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: The message of the refusal carries the prefix, the kernel error text and the findings
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: The message of a refused ModulePackage names every unset required value with its position
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: A value a component reads is named like a value no component reads
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: The message replaces no finding with a count and the reason stays ResolutionFailed
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: A package load failure lists every finding with its positions
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: Past the limit the message ends with a count of findings
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: A position in a file of the package is relative to the CUE module root
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: The text in front of the findings is the kernel's
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

### Requirement: The wording does not change the classification and a registry fetch failure keeps its own text
**Reason**: The message of a failed package load is now worded from the findings of the library.
**Migration**: See the added requirements of this capability.

## ADDED Requirements

### Requirement: A package whose values the module refuses fails when it loads
A ModulePackage whose values leave a required `#config` value unset, or do not fit `#config`, SHALL be refused when the package loads, with reason `ResolutionFailed`, `Ready=False` and `Stalled=True`. It SHALL NOT be retried on the registry backoff, and nothing SHALL be applied or pruned.

#### Scenario: Unset required value that no component reads

- **WHEN** a ModulePackage's module declares `#config: note: string` with no default, no component reads `note`, and the package's values do not set it
- **THEN** the ModulePackage reports `Ready=False` and `Stalled=True` with reason `ResolutionFailed`, the message names `values.note`, and no resource is applied

#### Scenario: A default that disagrees with the config default

- **WHEN** the module declares `#config: tier: string | *"a"` and the package's values hold `tier: string | *"b"`
- **THEN** the ModulePackage is refused and the message names `values.tier`

### Requirement: A package load failure is one line per problem with a position that does not move
The message SHALL hold one line for each finding of the library, the first problem first, each with at most one position. A position in a file of the package SHALL be written relative to the package's CUE module root, so the message of an unchanged package is the same on every reconcile. Findings left out SHALL be counted on a last line.

#### Scenario: The same package in another directory

- **WHEN** a refused package is loaded from two different extraction directories
- **THEN** both messages are equal and neither names an extraction directory

#### Scenario: A value of the wrong type

- **WHEN** a package's values hold `note: 7` for `#config: note: string`
- **THEN** the message is `values.note: got int 7, want string (instance.cue:<line>:<column>)`

### Requirement: The wording of a package failure does not change how it is classified
A registry fetch failure of the package load SHALL report `ResolutionFailed` and retry on the backoff, and its message SHALL name the module that was asked for.

#### Scenario: A registry fetch failure keeps its class

- **WHEN** the package load fails with the library's typed registry fetch failure
- **THEN** the failure retries on the backoff as before
