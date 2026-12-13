## MODIFIED Requirements

### Requirement: deps:cascade moves core to the core its catalog pins
`task deps:cascade` SHALL move core, under the key `opmodel.dev/core@v1`, in the four `test/fixtures/modules/*/cue.mod/module.cue` files and in `test/fixtures/catalogs/provider/cue.mod/module.cue` to the version that the file's catalog after the move pins (the higher of the file's catalog and the target catalog `K`; `K` for the provider fixture), and only when that is greater than the file's own core. Core SHALL never come from the newest published core directly.

#### Scenario: Catalog and core move as a consistent set
- **WHEN** the newest published catalog is newer than the sample's, and that catalog pins a core newer than the fixtures'
- **THEN** the sample, `catalog.go` and the four fixture modules name the new catalog, and the four fixture modules and the provider catalog fixture name the core that catalog pins

#### Scenario: Core already ahead of the catalog's core
- **WHEN** a fixture pins a core newer than the core catalog `K` pins
- **THEN** that fixture's core is left as it is and a warning names both versions

#### Scenario: Newer core published but not pinned by the catalog
- **WHEN** core `v1.2.1` is published and the newest catalog pins core `v1.2.0`
- **THEN** the fixtures' core stays at `v1.2.0`

### Requirement: deps:cascade honours a hold on core
In `task deps:cascade`, a hold on `opmodel.dev/core@v1` whose `max` is below the core the target catalog pins SHALL keep both the catalog and core at their current versions, with a warning.

#### Scenario: Core hold holds the catalog
- **WHEN** an in-date hold caps core below the core the newest catalog pins
- **THEN** neither the catalog nor core moves, and a warning names the catalog, the core it needs, and the hold

### Requirement: deps:cascade:module moves the module's catalog and core
`task deps:cascade:module` SHALL move the controller module's pins in `modules/opm_controller/cue.mod/module.cue` and nothing else, with the rules `deps:cascade` applies to a fixture module: the opm catalog `opmodel.dev/catalogs/opm@v4` to the newest published catalog `K` when it is below `K`, and core `opmodel.dev/core@v1` to the core the module's catalog pins after the move when that is greater. The module's pins are shipped pins: every user who installs the module receives them.

#### Scenario: Module pins move, image and version stay
- **WHEN** the newest published catalog is newer than the controller module's
- **THEN** the module's `cue.mod/module.cue` names the new catalog and the core it pins, `git diff --name-only` names only that file and the module's `cue.mod` files `tidy` writes, and the module's image reference, `identity.Version`, generated files, `CHANGELOG.md` and `RELEASE` are unchanged

### Requirement: deps:cascade:module honours holds and frozen paths
`task deps:cascade:module` SHALL apply holds and frozen paths under the same pin keys, `opmodel.dev/catalogs/opm@v4` and `opmodel.dev/core@v1`, so a hold on either holds the module too, and a `.cascade-frozen` entry for `modules/opm_controller` freezes only the module.

#### Scenario: Catalog hold holds the module
- **WHEN** an in-date hold on `opmodel.dev/catalogs/opm@v4` caps the catalog below the newest
- **THEN** the module's catalog moves no further than the hold

### Requirement: The module pull request title and body come from the resolver
The title and body of the `module-deps.yml` pull request SHALL come from the resolver's `title` and `body` with `.tasks/cascade/module-classes`, which classifies every path under `modules/opm_controller/` as shipped, and `.tasks/cascade/module-pins.sh`, which prints two rows keyed `opmodel.dev/catalogs/opm@v4` and `opmodel.dev/core@v1`, displayed as the controller module's opm catalog and core. Because that report is its own, each key appears once.

#### Scenario: Pin report keys are unique
- **WHEN** the resolver reads `.tasks/cascade/module-pins.sh WORKTREE`
- **THEN** it accepts the report, and `pins.sh WORKTREE` for the repository's cascade lists no row for the module

## ADDED Requirements

### Requirement: A move across a core major is made with the cue module commands
When the kernel moves to another core major, each module file that `cue` resolves, the controller module's included, SHALL cross to the new core key with `cue mod get` and `cue mod tidy` in its own directory, in the change that moves the kernel. No pin SHALL be edited by hand. After the crossing, both tasks and both pin reports SHALL name core under the new key only.

#### Scenario: The pin reports name core at major 1
- **WHEN** `.tasks/cascade/pins.sh WORKTREE` and `.tasks/cascade/module-pins.sh WORKTREE` run on the tree after the move
- **THEN** each prints one core row with the key `opmodel.dev/core@v1`, and none prints a row with the key `opmodel.dev/core@v2`

#### Scenario: The tasks find nothing to move after the crossing
- **WHEN** `task -x deps:cascade` and `task -x deps:cascade:module` run on the tree after the move, with the newest published versions equal to the tree's
- **THEN** each exits 3 and changes no file

### Requirement: A module file that no tool resolves stays on its core major
As in requirement "A move across a core major is made with the cue module commands": A module file whose deps no tool resolves SHALL stay as it is, with an entry in `.cascade-frozen` that gives the reason.

#### Scenario: The one module file on core 2 is frozen
- **WHEN** the tracked `cue.mod/module.cue` files are searched for `opmodel.dev/core@v2`
- **THEN** the only file found is the test module of the controller module's release gate, and `.cascade-frozen` lists it with its reason
