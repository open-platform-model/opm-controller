## ADDED Requirements

### Requirement: A refused identity change names module paths
`status.lastAppliedModulePath` MUST hold the module path of the last apply that succeeded. When it and the path of the refused render are known and differ, the `IdentityChangeUnsettled` message MUST name both and say to restore the recorded one.

#### Scenario: A second change before the first is settled
- **WHEN** a render is refused because an earlier identity change is not finished
- **THEN** the message names the module path to restore and the new one

### Requirement: A demand on a disabled provider names it
When a render is refused because nothing provides a contract that a TransformerRegistration provides from a catalog the Platform has disabled, the message MUST name that catalog and the setting that enables it.

#### Scenario: The provider's catalog is switched off
- **WHEN** an instance needs a contract of a claim whose catalog is disabled
- **THEN** its message says to set `spec.registry[<catalog>].enable` to true
