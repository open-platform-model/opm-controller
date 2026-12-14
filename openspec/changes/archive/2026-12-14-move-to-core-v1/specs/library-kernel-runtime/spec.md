## MODIFIED Requirements

### Requirement: Kernel configured from existing inputs

The controller SHALL configure the Kernel from inputs the process already accepts:
the registry mapping from the `--registry` flag (falling back to `OPM_REGISTRY`)
via `kernel.WithRegistry`, and a logger bridged to the controller's logging
backend via `kernel.WithLogger`. The Kernel SHALL use the default OCI-backed
schema loader resolving `opmodel.dev/core@v1`. The controller MUST NOT introduce a
new flag or environment variable for Kernel configuration in this change.

#### Scenario: Registry sourced from existing flag

- **WHEN** the controller is started with `--registry` set (or `OPM_REGISTRY` in the environment)
- **THEN** that same value configures the Kernel's registry mapping
- **AND** no additional registry flag or env var is introduced

#### Scenario: The default schema is on core major 1

- **WHEN** the Kernel is constructed with no schema loader of the controller's own
- **THEN** the resolved core schema version is a release of `opmodel.dev/core@v1`, and the platform module that the controller generates pins `opmodel.dev/core@v1` at that version

### Requirement: Core-schema resolution verified at startup

The controller SHALL verify that the Kernel can resolve the OPM core schema during
startup, before the manager begins serving. On success it SHALL log the resolved
core schema version. On failure it SHALL fail startup with a clear error rather
than deferring the failure to the first reconcile.

#### Scenario: Schema resolves successfully

- **WHEN** the Kernel is constructed against a reachable registry holding `opmodel.dev/core@v1`
- **THEN** startup completes
- **AND** the controller logs the resolved core schema version

#### Scenario: Schema unreachable fails fast

- **WHEN** the Kernel cannot resolve the core schema at startup (unreachable or misconfigured registry)
- **THEN** the controller fails startup with an error naming the schema-resolution failure
- **AND** the manager does not begin reconciling

## ADDED Requirements

### Requirement: The render on core 1 was compared with the render before the move

The rendered objects of the controller module and of the fixture modules `hello`, `hello_web`, `podinfo` and `redis` SHALL have been compared between the controller before the move (core 2.0.0-beta.4, catalog 4.8.0) and after it (core 1.2.0, catalog 4.9.0), and SHALL be equal byte for byte. The comparison SHALL live in the change as the record, made on a trial of the move and again on the built branch.

#### Scenario: The record shows equal bytes on the built branch

- **WHEN** the record of the comparison in the change is read
- **THEN** it names the two controllers, the five modules and one sha256 for the rendered objects of each module, equal before and after, for the trial and for the built branch
