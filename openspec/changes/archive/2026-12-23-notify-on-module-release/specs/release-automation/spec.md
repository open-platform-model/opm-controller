## RENAMED Requirements

- FROM: `### Requirement: The notify-downstream job runs only after a published controller release`
- TO: `### Requirement: The notify-downstream job runs only after a published release`

## MODIFIED Requirements

### Requirement: The notify-downstream job needs release-please and publish-release
The release workflow SHALL contain a job `notify-downstream`, owned by this repo, that needs `release-please`, `publish-release`, `module-manifest` and `module-publish-release`, runs on `ubuntu-latest`, declares `environment: cascade`, has a 20-minute timeout, grants `contents: read` and no other permission.
It SHALL NOT wait for, or be skipped by, `publish-docs`.
(Requirement: The notify-downstream job has exactly one step, the cascade action)

#### Scenario: Docs failure does not hold notify
- **WHEN** `publish-docs` fails and `publish-release` succeeds
- **THEN** `notify-downstream` still runs

### Requirement: The notify-downstream job has exactly one step, the cascade action
The release workflow SHALL contain a job `notify-downstream`, owned by this repo, that has exactly one step: the action `open-platform-model/.github/.github/actions/cascade-notify` at the repo's pinned `.github` `main` SHA, with the inputs `tag`, `client-id: ${{ vars.CASCADE_APP_CLIENT_ID }}` and `private-key: ${{ secrets.CASCADE_APP_PRIVATE_KEY }}` and no other input.
(Requirement: The notify-downstream job needs release-please and publish-release)

#### Scenario: A step added beside the action is refused
- **WHEN** a pull request adds a checkout or a `run:` step to `notify-downstream`
- **THEN** the `Lint` job's "Verify the cascade wiring" step fails naming `release.yml:notify-downstream step count`

### Requirement: The notify-downstream job runs only after a published release
As in requirement "The notify-downstream job needs release-please and publish-release": It SHALL run only when `publish-release` or `module-publish-release` succeeded and the repo variable `CASCADE_NOTIFY` is not `off`. A skipped or failed job of the other release SHALL NOT hold it.

#### Scenario: Release left a draft does not notify
- **WHEN** `publish-examples` fails, so `publish-release` does not run and the release stays a draft
- **THEN** `notify-downstream` does not run, and "Re-run failed jobs" that completes and publishes the release also runs `notify-downstream`

#### Scenario: Failed notify is recovered without republishing
- **WHEN** `publish-release` succeeded and `notify-downstream` failed, for example because the App installation was suspended
- **THEN** "Re-run failed jobs" re-runs only `notify-downstream`, and the release stays as it is

#### Scenario: Notify switched off
- **WHEN** the repo variable `CASCADE_NOTIFY` is `off` and a release is published
- **THEN** `notify-downstream` is skipped, the release is still published, and the cli's daily sweep picks the release up

#### Scenario: Run without a release
- **WHEN** a push to `main` cuts no release
- **THEN** `notify-downstream` is skipped

#### Scenario: Module-only release does not notify
- **WHEN** a push to `main` creates only `opm_controller-v0.2.0`
- **THEN** `notify-downstream` is skipped, and no dispatch carries an empty tag

#### Scenario: A module release notifies
- **WHEN** a run releases only the controller module and `module-publish-release` succeeds
- **THEN** `notify-downstream` runs, although `publish-release` is skipped

#### Scenario: A module release left a draft does not notify
- **WHEN** `module-manifest` fails, so `module-publish-release` does not run
- **THEN** `notify-downstream` does not run, and the recovery dispatch that publishes the module release runs it

## ADDED Requirements

### Requirement: The notify-downstream job sends a controller tag
The `tag` input SHALL be the controller tag that the run released, else the tag of the controller release that the released module deploys. The cascade action refuses a module tag.

#### Scenario: A module release sends a controller tag
- **WHEN** a run releases only the module `opm_controller-v1.0.3`, which deploys the controller `v1.0.3`
- **THEN** the action gets the tag `v1.0.3`
