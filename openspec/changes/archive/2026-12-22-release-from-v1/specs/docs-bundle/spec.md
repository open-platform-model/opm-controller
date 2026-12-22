## ADDED Requirements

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

## MODIFIED Requirements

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
