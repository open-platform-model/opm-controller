## REMOVED Requirements

### Requirement: The example test module fleet is the workload fleet and the backup fixture set

**Reason**: Its scenario names the v2 line and `opmodel.dev/core@v2`. The fleet is on core major 1 after the move.

**Migration**: The requirement "The example test module fleet is the workload fleet and the backup fixture set, on core major 1" takes its place with the same fleet.

### Requirement: The backup catalog fixture keeps a core pin older than ProvidesSince while the fold exists

**Reason**: Core major 1 has no release before 1.2.0 that builds a catalog, and 1.2.0 is the library's `ProvidesSince`. So no catalog on the kernel's core major can pin an older core, and a platform on core 1 does not build with a catalog on an old core 2 release.

**Migration**: The backup catalog fixture pins core `v1.2.0`. The acceptance spec that relied on the older pin is removed with its requirements in `registration-acceptance`. Library keeps the rule for an older pin in its own offline test.

## ADDED Requirements

### Requirement: The example test module fleet is the workload fleet and the backup fixture set, on core major 1
The example test module fleet SHALL be the workload fleet `hello`, `hello_web`, `podinfo` and `redis`, plus the backup fixture set `backup_provider` and `backup_consumer`. Each module SHALL import `opmodel.dev/core@v1`. Catalog imports SHALL stay on the versioned packages of `opmodel.dev/catalogs/opm@v4`, at a catalog release that is built on core 1. Each module's `moduleinstance.yaml` SHALL pin the module's current published `v`-prefixed version.

#### Scenario: Fleet renders on core major 1

- **WHEN** each workload fleet member is loaded and rendered
- **THEN** it renders against `opmodel.dev/core@v1` and the versioned catalog packages without error

#### Scenario: No fixture pins core 2

- **WHEN** the tracked `cue.mod/module.cue` files under `test/fixtures` and `modules/opm_controller` are read
- **THEN** each pins `opmodel.dev/core@v1` and none pins `opmodel.dev/core@v2`

## MODIFIED Requirements

### Requirement: Each fleet module carries an identity package that its metadata derives from
As in requirement "The example test module fleet is the workload fleet and the backup fixture set, on core major 1": Each SHALL carry an `identity/identity.cue` package as the single source of its module path and version (core `#IdentityPackage`), and its `#Module.metadata` SHALL DERIVE from that package rather than restate it: `metadata.modulePath` is the identity package's `ModulePath`, `metadata.version` its `Version`, and `metadata.name` the path's leaf in snake case.

#### Scenario: Metadata derives from identity

- **WHEN** a fixture's `identity/identity.cue` declares a path and version
- **THEN** its `metadata.modulePath`, `metadata.version`, and `metadata.name` evaluate to values derived from that package
- **AND** `opm module publish` reports no derivation disagreement
