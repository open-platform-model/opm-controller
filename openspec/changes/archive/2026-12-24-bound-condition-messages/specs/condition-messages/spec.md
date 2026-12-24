## ADDED Requirements

### Requirement: No condition message comes near the size limit
Every condition message of the four kinds SHALL be at most 16384 bytes. A longer one SHALL keep whole lines from the first and count the rest. A note of the Platform SHALL name at most five contracts and count the others, and SHALL stay on the message and the event when the findings are cut.

#### Scenario: Six hundred unresolved demands

- **WHEN** a render has 600 unresolved demands
- **THEN** the status is written, and the message ends with the note that names five contracts and counts 595 more

### Requirement: A module finding and a temporary directory are not mistaken for the user's
A finding of a failed module acquisition SHALL start with `spec.module`. No condition message SHALL name a directory the controller made for one reconcile or one generation. A skew refusal SHALL say that `spec.skewPolicy` of the Platform refuses the module.

#### Scenario: A published module that does not build

- **WHEN** the module of a ModuleInstance fails to build with a finding at `metadata.name`
- **THEN** the message starts with `spec.module: metadata.name`

### Requirement: A failed catalog reads the same on the claim and on its instance
A catalog that cannot be acquired SHALL be worded from the library's findings on the TransformerRegistration and on the ModuleInstance that renders it.

#### Scenario: A catalog that the registry does not hold

- **WHEN** a claim names a catalog version that does not exist
- **THEN** both conditions say that it is not in the registry
