## MODIFIED Requirements

### Requirement: The refusal message has a fixed form with one finding per unset required value
The message SHALL be `building the instance: instance "<name>": not fully concrete: ` followed by one finding for every unset required value, `values.<field>: incomplete value <type> (<file>:<line>:<column>)` with the position of its `#config` declaration, joined by `; `. A nested field SHALL be named by its full path (`values.db.host`).

#### Scenario: The message form
- **WHEN** a ModuleInstance leaves a required `#config` value of its module unset
- **THEN** the message is `building the instance: instance "<name>": not fully concrete: ` followed by one finding for every unset required value, `values.<field>: incomplete value <type> (<file>:<line>:<column>)` with the position of its `#config` declaration, joined by `; `, and a nested field is named by its full path (`values.db.host`)

### Requirement: A value a component reads is named like a value no component reads
The message SHALL be `building the instance: instance "<name>": not fully concrete: ` followed by one finding for every unset required value, `values.<field>: incomplete value <type> (<file>:<line>:<column>)` with the position of its `#config` declaration, joined by `; `. A value a component reads SHALL be named like a value no component reads, and the message SHALL NOT name the place in a component that reads it.

#### Scenario: Three unset values, one read by a component, one nested

- **WHEN** a module declares `#config: {note: string, db: host: string, greeting: string}` with no defaults, one component reads `greeting`, and a ModuleInstance of it sets none of them
- **THEN** the message names `values.note`, `values.db.host` and `values.greeting`, each as `incomplete value string` with its position, and names no path under `components`
- **AND** the ModuleInstance reports `Ready=False` and `Stalled=True` with reason `RenderFailed`

#### Scenario: Setting one value removes its finding only

- **WHEN** the same ModuleInstance sets `note` and leaves the other two unset
- **THEN** the message names `values.db.host` and `values.greeting` and does not name `values.note`

### Requirement: The controller words the findings from the kernel typed error tree
The message SHALL be `building the instance: instance "<name>": not fully concrete: ` followed by one finding for every unset required value, `values.<field>: incomplete value <type> (<file>:<line>:<column>)` with the position of its `#config` declaration, joined by `; `. The controller SHALL word the findings from the kernel's typed error tree; the kernel's own text names the first finding and counts the rest.

#### Scenario: The findings come from the typed error tree
- **WHEN** the kernel refuses a ModuleInstance with several unset required values
- **THEN** the controller words the findings from the kernel's typed error tree, though the kernel's own text names the first finding and counts the rest
