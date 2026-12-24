## MODIFIED Requirements

### Requirement: The platform package is generated from the Platform spec and the accepted and active claims
The controller SHALL generate the platform package from exactly two inputs: the `Platform` CR's spec, and the set of claims that are both accepted and active. Each claim SHALL contribute the catalog build of its last acceptance (`status.acceptedCatalog`), not the build its spec names. A platform with no active claims SHALL generate the package it would have generated from its spec alone.

#### Scenario: An active claim's catalog reaches the generated package

- **WHEN** a claim becomes active
- **THEN** the regenerated package carries that provider catalog as a registry entry at the claim's accepted version

#### Scenario: No active claims leaves generation unchanged

- **WHEN** no claim is active
- **THEN** the generated package is a function of the `Platform` spec alone

#### Scenario: An edit that is not judged changes nothing

- **WHEN** an active claim's `spec.version` or `spec.catalog` is changed and no verdict has been reached for the edit
- **THEN** the package identity and the registry entries keep the accepted build

#### Scenario: An accepted edit regenerates the package

- **WHEN** the edit is accepted
- **THEN** the platform package is regenerated with the new build

#### Scenario: A claim accepted before the field existed follows its spec

- **WHEN** an active claim with `status.accepted` true and no `status.acceptedCatalog` is read
- **THEN** it contributes the catalog and version of its spec
