# docs-bundle Specification

## Purpose
The controller's docs bundle, `docs/opm-controller`: the authored pages under `docs/site/` and the resource reference that docs-kit generates from the CRDs and samples, checked on every pull request, published as `edge` from `main` and as a signed bundle on every release, with its docs-kit release pinned in one place per form.

## Requirements

### Requirement: Every controller release publishes its docs bundle

On `main`, `release.yml` SHALL run a `publish-docs` job that calls docs-kit's `publish.yml` with `project: opm-controller`, `mode: release` and the release's tag, only when the controller package `"."` created a release and only after `image-release` succeeded. A module-only release SHALL NOT run it. `publish-release` SHALL NOT wait for it. On `v1`, see "A release on v1 publishes its docs through main".

#### Scenario: A release publishes its bundle

- **WHEN** the release PR for `v1.0.0-beta.5` merges and `image-release` succeeds
- **THEN** `publish-docs` publishes `ghcr.io/open-platform-model/docs/opm-controller` for `1.0.0-beta.5`, signed by the controller's workflow

#### Scenario: A failed image publishes no docs

- **WHEN** `image-release` fails
- **THEN** `publish-docs` is skipped, and `docs.yml` dispatched with `mode: release` and the tag recovers the bundle once the release is fixed

#### Scenario: A module release publishes no controller bundle

- **WHEN** only `opm_controller-v0.2.0` is created
- **THEN** `publish-docs` is skipped

### Requirement: Pull requests check the bundle and main publishes edge

`.github/workflows/docs.yml` SHALL run `publish.yml` in `check` mode on every pull request (permissions `contents: read`, `packages: read`), in `edge` mode on every push to `main`, and on `workflow_dispatch` in the `release` or `revision` mode with a `tag` and, for `revision`, a `fix` commit or the boolean `refresh-units` (default false); the publishing jobs SHALL hold only `contents: read`, `packages: write` and `id-token: write`, and the workflow SHALL declare `permissions: {}` at the top.

#### Scenario: A pull request that breaks the bundle fails its check

- **WHEN** a pull request adds a link to `/catalogs/opm/4.4/` to a page under `docs/site/`
- **THEN** the `Docs / check` job fails, naming the page and the link, because a docs page reaches the Catalogs tab only through its root or a major (docs-kit C11)

#### Scenario: A merge to main publishes edge

- **WHEN** a commit lands on `main`
- **THEN** the `edge` job publishes that commit as the `edge` build of `docs/opm-controller`

#### Scenario: A dispatch refreshes the module version

- **WHEN** `docs.yml` is dispatched on `main` with `mode=revision`, a `tag` and `refresh-units=true`
- **THEN** the dispatch job passes `refresh-units: true` to `publish.yml`

### Requirement: The docs-kit release is pinned once per form and the forms agree

`.opm-docs-version` SHALL hold one docs-kit release tag, and every `open-platform-model/docs-kit/.github/workflows/publish.yml@<ref>` under `.github/workflows/` SHALL name that same tag, never a SHA (docs-kit C5, C9). `task docs:pins:check` SHALL refuse a disagreement offline; the `Lint` workflow and `task docs:bundle:check` SHALL run it.

#### Scenario: A half-moved pin is refused

- **WHEN** `.opm-docs-version` names `v0.4.0` and `release.yml` still names `publish.yml@v0.3.0`
- **THEN** the `Lint` workflow's pins step fails, listing the stale ref

#### Scenario: Agreeing pins pass

- **WHEN** both forms name `v0.4.0`
- **THEN** `task docs:pins:check` passes

### Requirement: The opm-controller docs project is placed in the docs tree and versioned from tags
The repository SHALL declare one docs-kit project, `opm-controller`, in `docs-kit.cue`: placed in a site version's `/docs/` tree, owning `reference/controller/`, versioned from tags with the prefix `v`.

#### Scenario: The project is placed in the docs tree
- **WHEN** `docs-kit.cue` is read
- **THEN** it declares the project `opm-controller`, placed in a site version's `/docs/` tree, owning `reference/controller/`, versioned from tags with the prefix `v`

### Requirement: The opm-controller docs project builds from a markdown source and a crd source
The repository SHALL declare one docs-kit project, `opm-controller`, in `docs-kit.cue`: built from a `markdown` source over `docs/site` and a `crd` source over `config/crd/bases` with samples from `config/samples` (picked by kubebuilder file name, those referencing `testing.opmodel.dev` hidden, the two kubebuilder scaffold labels stripped) in the section layout at `reference/controller/`.

#### Scenario: The test fixture is not shown as an example

- **WHEN** the ModuleInstance sample `config/samples/opmodel.dev_v1alpha1_moduleinstance.yaml` references `testing.opmodel.dev`
- **THEN** the ModuleInstance page has no Example part, and `opmodel.dev_v1alpha1_moduleinstance_jellyfin.yaml` is not read

### Requirement: The opm-controller docs project sets the section weight, the reconciledBy entries and plain-text citations
The repository SHALL declare one docs-kit project, `opm-controller`, in `docs-kit.cue`: the section weight 7, one `reconciledBy` entry per kind, and enhancement citations left as plain text, not links.

#### Scenario: An enhancement citation stays plain text

- **WHEN** a CRD description cites `(enhancement 0015)`
- **THEN** the generated page shows `(enhancement 0015)` as plain text, with no link

### Requirement: The bundle carries the authored pages and the generated reference and is built by task docs:bundle
As in requirement "The opm-controller docs project is placed in the docs tree and versioned from tags": The bundle SHALL carry the authored pages under `docs/site/` and the generated resource reference together (docs-kit DESIGN decision 20). `task docs:bundle` SHALL build it into `out/opm-controller/` and `task docs:bundle:check` SHALL build and lint it without publishing.

#### Scenario: The bundle holds both kinds of page

- **WHEN** `task docs:bundle` runs on a clean checkout
- **THEN** `out/opm-controller/content/` holds the authored pages under `start/`, `operating/` and `diagnostics/`, and under `reference/controller/` the index `_index.md` and one page for each of the four kinds

#### Scenario: A CRD that is not a CustomResourceDefinition is refused

- **WHEN** a file in `config/crd/bases` holds a document of another kind
- **THEN** `task docs:bundle:check` fails, naming the file

### Requirement: The docs bundle records the version of the controller module

`docs-kit.cue` SHALL declare the unit `opm-controller-module` for the bundle `opm-controller`, with the key `modules/opm_controller` of `.release-please-manifest.json`, so that every build of the bundle records the version of the controller module under `units` in its `manifest.json`. The key SHALL be a package of `release-please-config.json`. The pinned docs-kit release SHALL be 0.12.0 or later, the first release that records units and knows the version placeholders.

#### Scenario: A build records the unit

- **WHEN** `task docs:bundle` runs on a tree whose release manifest holds `0.2.2` for `modules/opm_controller`
- **THEN** `out/opm-controller/manifest.json` holds `"units": {"opm-controller-module": "0.2.2"}`

#### Scenario: The unit names a package of the release config

- **WHEN** `docs-kit.cue`, `.release-please-manifest.json` and `release-please-config.json` are read
- **THEN** the key of the unit `opm-controller-module` is a key of the release manifest whose value is a version without `v`, and a package of the release config

#### Scenario: A dropped unit is refused

- **WHEN** an edit removes the unit from `docs-kit.cue`
- **THEN** `task dev:test` fails and names the unit `opm-controller-module`

#### Scenario: The pinned release records units

- **WHEN** `.opm-docs-version` is read
- **THEN** it names the docs-kit release `v0.12.0` or a later one

### Requirement: A release of the controller module refreshes its version in the docs bundle

On `main`, `release.yml` SHALL run a job `module-docs-refresh` that calls `publish.yml` with `mode: revision`, `refresh-units: true` and the tag of the controller release that the released module deploys. It SHALL run only after the module's release is public, on a push and on the recovery dispatch. It SHALL hold only `contents: read`, `packages: write` and `id-token: write`. No other job SHALL need it. On `v1`, see "A module release on v1 refreshes through main".

#### Scenario: A module release refreshes the bundle of the controller that it deploys

- **WHEN** the release of `opm_controller-v0.2.3` becomes public, and that module deploys the controller `v1.0.0-beta.13`
- **THEN** `module-docs-refresh` calls `publish.yml` with the tag `v1.0.0-beta.13`, the mode `revision` and `refresh-units: true`, so the next revision of that bundle records `0.2.3`

#### Scenario: A controller release alone starts no refresh

- **WHEN** only the controller release `v1.0.0` is created
- **THEN** the job that makes a module release public does not run, and `module-docs-refresh` is skipped

#### Scenario: The recovery dispatch refreshes too

- **WHEN** the release run is dispatched by hand for the tag of a module release, and makes that release public
- **THEN** `module-docs-refresh` runs, although the job `release-please` was skipped

#### Scenario: The refresh holds no other grant

- **WHEN** the job `module-docs-refresh` is read
- **THEN** its permissions are `contents: read`, `packages: write` and `id-token: write`, and nothing else

#### Scenario: A failed refresh holds no release

- **WHEN** `module-docs-refresh` fails
- **THEN** the release of the module stays public and no other job is skipped, because no job needs it

### Requirement: The controller tag script names the controller release that the module deploys

`hack/controller-module/controller-tag.sh` SHALL print `v` followed by the `Version` of the module's controller package. It SHALL exit 1 and print no tag when that value is not a release version, and SHALL exit 2 when the file does not exist.

#### Scenario: The module names a release

- **WHEN** the script runs with no argument in a tree whose `modules/opm_controller/controller/controller.cue` holds `Version: "1.0.0-beta.13"`
- **THEN** the script prints `v1.0.0-beta.13` and exits 0

#### Scenario: The module names no release version

- **WHEN** the controller package holds `Version: "next"`
- **THEN** the script prints no tag, names the file and the value on standard error, and exits 1

#### Scenario: The file is missing

- **WHEN** the script is given a path that does not exist
- **THEN** it prints no tag and exits 2

### Requirement: The release run reads the controller release without holding the module release

The job of `release.yml` that attaches the install manifest SHALL run the controller tag script on the tree of the module release tag, and SHALL give what it prints as the job output `controller_tag`. A failure of the script SHALL NOT fail that job.

#### Scenario: The manifest job names the controller release

- **WHEN** the job that attaches the install manifest runs on the tag of a module release
- **THEN** its output `controller_tag` is what the script prints for the tree of that tag

#### Scenario: A failed read holds no release

- **WHEN** the script fails in a release run of the module
- **THEN** the job that attaches the install manifest still succeeds, its output `controller_tag` is empty, and `module-docs-refresh` stops on the missing tag

### Requirement: The install page names its versions through placeholders

`docs/site/start/install-the-controller.md` SHALL name the controller release, the release of the controller module and the build of the opm catalog through the docs-kit placeholders `{{opm:opm-controller.version}}`, `{{opm:opm-controller-module.version}}` and `{{opm:catalog-opm.version}}`, which the site fills when it pulls the docs bundle. No page under `docs/site/` SHALL hold a release-please version block.

#### Scenario: The install page names its three versions through placeholders

- **WHEN** the install page is read
- **THEN** it holds each of the three placeholders at least once

#### Scenario: No site page holds a release tool block

- **WHEN** the pages under `docs/site/` are read
- **THEN** none of them holds the text `x-release-please`

### Requirement: The install page says what a catalog on another core major shows

The install page SHALL say what a build of the opm catalog on another core major than the controller shows: the Platform reports `READY` `False` with the reason `CoreMajorMismatch`, its message names the catalog and both core majors, and a running controller keeps the last good platform in use. It SHALL say what an instance reports after a restart of the controller. It SHALL NOT say that such a build gives `Generated`, `RenderFailed` or `BuildFailed`.

#### Scenario: A catalog on another core major

- **WHEN** a reader reads the step that creates the Platform
- **THEN** it names `CoreMajorMismatch` for a build of the catalog on another core major, and no sentence says that such a build gives `Generated`, `RenderFailed` or `BuildFailed`

#### Scenario: A restart of the controller after a core major refusal

- **WHEN** a reader reads what the step says of a restart of the controller
- **THEN** it says that no platform is held until the Platform builds again, and that an instance reports `PlatformNotReady` when its inputs change or once `--drift-render-interval` has passed, and no sentence says that an unchanged instance keeps its last render with no bound in time

### Requirement: The install page gives the order of a move from the core 2 line

The install page SHALL give the order for a cluster whose controller was built on core 2: the controller, then the Platform at a build of the opm catalog from `4.9.0` on, then each instance at a release of its module that is built on core 1. It SHALL say that the workloads keep running, and SHALL link to the releases of the repository.

#### Scenario: A cluster from the core 2 line

- **WHEN** a reader reads the step that installs the controller
- **THEN** one paragraph gives the order controller, Platform, instances, says that a failed render applies nothing and deletes nothing, and links to `https://github.com/open-platform-model/opm-controller/releases`

### Requirement: The install page is worded for a stable release

The install page SHALL NOT say that a controller release is marked Pre-release, and SHALL NOT name a form of the module version that holds only for major 0 of the controller module.

#### Scenario: A stable release

- **WHEN** the install page is read
- **THEN** it holds no sentence on a Pre-release mark, and it names the forms of `--version` as `X.Y.Z` and `vN`

### Requirement: A release on v1 publishes its docs through main
A controller release on `v1`, where `publish.yml` refuses to publish, SHALL start `docs.yml` on `main` with `mode=release` and the tag, after `image-release` succeeded, in a job that holds `actions: write` alone.

#### Scenario: A release on v1
- **WHEN** the release PR for `v1.0.1` merges into `v1` and `image-release` succeeds
- **THEN** `publish-docs` is skipped, and the run starts `docs.yml` on `main` with `mode=release` and `tag=v1.0.1`

### Requirement: A module release on v1 refreshes through main
A module release on `v1` SHALL start `docs.yml` on `main` with `mode=revision`, the deployed controller tag and `refresh-units=true`, after the module release is public, in a job that holds `actions: write` alone and that no job needs. The job SHALL fail when no tag was named.

#### Scenario: A module release on v1
- **WHEN** the release of `opm_controller-v1.0.1` on `v1` becomes public, and that module deploys `v1.0.1`
- **THEN** the run starts `docs.yml` on `main` with `mode=revision`, `tag=v1.0.1` and `refresh-units=true`
