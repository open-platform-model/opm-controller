## ADDED Requirements

### Requirement: One release workflow serves main and v1
`release.yml` SHALL run on a push to `main` and to `v1`, named one by one, and SHALL give release-please `target-branch` set to the pushed branch, so a release pull request targets the branch it releases from. A push to `v1` SHALL release the controller and the controller module as a push to `main` does, except that the docs bundle is published through `docs.yml` on `main` (see `docs-bundle`).

#### Scenario: A fix on v1
- **WHEN** a `fix` commit lands on `v1` and the last release of the branch is `v1.0.0`
- **THEN** release-please opens a release pull request into `v1` that proposes `v1.0.1`

### Requirement: A release branch releases only its own major
`release.yml` SHALL run `.github/scripts/release-line.sh check` with the pushed branch in a job of its own, with `contents: read` and no Environment, that release-please needs. The required `Lint` job SHALL run the same check with the base branch on every pull request. On a branch `v<N>` only a version of major N SHALL be allowed to release. On another branch a major that has a branch `v<major>` SHALL be refused.

#### Scenario: A breaking change on v1
- **WHEN** a release pull request into `v1` proposes `v2.0.0`
- **THEN** its `Lint` check fails and names the branch rule

#### Scenario: A fix release on main after the branch exists
- **WHEN** the branch `v1` exists and a release pull request into `main` proposes `v1.0.1`
- **THEN** its `Lint` check fails, and a push of that manifest to `main` stops before release-please

#### Scenario: main proposes a version that v1 released
- **WHEN** `v1.0.1` is tagged on `v1` and a release pull request into `main` proposes `v1.0.1`
- **THEN** its `Lint` check fails, because the tag is not in the history of `main`

### Requirement: The latest mark goes to the highest final version
The publish job SHALL publish a controller release with `make_latest=false` when `release-line.sh latest` does not name its tag the highest final version. A controller module release SHALL never take the mark.

#### Scenario: A patch of an older major
- **WHEN** `v2.0.0` is released and `v1.0.2` is published after it
- **THEN** `v1.0.2` is published with `make_latest=false`

#### Scenario: A patch while the next major is a prerelease
- **WHEN** the highest tags are `v2.0.0-beta.1` and `v1.0.1`
- **THEN** `v1.0.1` takes the mark

## MODIFIED Requirements

### Requirement: A Release PR is told by its head branch
As in requirement "The release-pin gate is a step of an existing job": A PR is a Release PR when `${{ github.head_ref || github.ref_name }}` starts with `release-please--`, except the controller module's release PR (`release-please--branches--<main or v1>--components--opm_controller`): the module release gate (`controller-module-release`) checks its pins. On pull requests that are not Release PRs the gate step SHALL be skipped.

#### Scenario: Ordinary PRs skip the gate
- **WHEN** a pull request's head branch does not start with `release-please--`
- **THEN** the gate step is skipped and the job's result depends only on its other steps

#### Scenario: The module's release PR skips the gate
- **WHEN** the head branch is `release-please--branches--main--components--opm_controller` or `release-please--branches--v1--components--opm_controller`
- **THEN** the release-pin gate step is skipped and the module release gate step runs
