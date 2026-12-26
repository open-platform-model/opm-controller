## ADDED Requirements

### Requirement: Every event note fits an event
The controller MUST cut the note of every event of a ModuleInstance, a ModulePackage, a Platform and a TransformerRegistration to the length the API server accepts, so that a long message writes an event too.

#### Scenario: A very long error
- **WHEN** an apply fails with a message longer than an event note may be
- **THEN** a Warning event is written with the message cut and ending in `...`
