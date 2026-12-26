## ADDED Requirements

### Requirement: A skipped contract is no demand
A CLI-managed ModuleInstance MUST NOT count as a user of a provider for a contract that the annotation `module-instance.opmodel.dev/skipped-contracts` names. On a controller-managed instance the annotation MUST be ignored.

#### Scenario: Applied without the provider
- **WHEN** the only instance that demands a contract was applied by the CLI with that contract skipped
- **THEN** the provider of the contract can be deleted
