## ADDED Requirements

### Requirement: A refused registry names the next step
A message about a failed registry request that was refused, or that can have been refused, SHALL name `registryAuth.secretName` of the controller module. A message about another failure SHALL NOT name it.

#### Scenario: A refused login

- **WHEN** the registry answers 401
- **THEN** the message says that the registry refused access and names `registryAuth.secretName`

#### Scenario: A rate limit

- **WHEN** the registry answers 429
- **THEN** the message says to try again later and names no login
