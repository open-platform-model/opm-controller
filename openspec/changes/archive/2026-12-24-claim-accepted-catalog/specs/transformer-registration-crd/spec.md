## ADDED Requirements

### Requirement: The claim status carries the accepted catalog build

`TransformerRegistrationStatus` SHALL carry the optional field `acceptedCatalog`, with the required fields `catalog` and `version`: the catalog build that the platform uses for this claim while it is active. It SHALL be absent when the claim is not accepted.

#### Scenario: An accepted claim shows the build in use

- **WHEN** an accepted claim is read after its spec was edited and before the edit is judged
- **THEN** `status.acceptedCatalog` names the build of the acceptance, and the spec names the new one
