## ADDED Requirements

### Requirement: An accepted claim of a disabled catalog says so
When the Platform has the catalog of an accepted claim disabled, the message of the claim's `Ready` condition MUST say so and name the `spec.registry` entry that enables it.

#### Scenario: The catalog is switched off
- **WHEN** a claim is accepted and `spec.registry` of the Platform holds its catalog with `enable: false`
- **THEN** the claim's message names the Platform and the entry to enable
