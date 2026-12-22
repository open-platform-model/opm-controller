## ADDED Requirements

### Requirement: The release key jobs run on the release branches only
The jobs that read the release App key SHALL run on `main` or `v1` only: `release.yml` on a push to either, the `publish` job of `module-image.yml` on `refs/heads/main` or `refs/heads/v1`, and the `publish` job of `module-deps.yml` on `refs/heads/main`.

#### Scenario: A dispatch from another branch
- **WHEN** `module-image.yml` is dispatched on a branch other than `main` and `v1`
- **THEN** its `publish` job is skipped

## MODIFIED Requirements

### Requirement: Every job that reads the release App key runs in the release Environment
Every job that reads `secrets.RELEASE_APP_PRIVATE_KEY` SHALL declare `environment: release`, and no other job SHALL declare that Environment. Today those jobs are `release.yml`'s `release-please` and `module-identity-advance`, and the `publish` jobs of `module-image.yml` and `module-deps.yml`. Each of them SHALL be a job of a top-level run: no workflow that names the key SHALL declare a `workflow_call` trigger.

#### Scenario: Every key reader runs in the release Environment
- **WHEN** `.github/workflows/` is searched for `RELEASE_APP_PRIVATE_KEY`
- **THEN** every job that names it declares `environment: release`, and no other job declares `release`

#### Scenario: Key not yet moved
- **WHEN** Environment `release` has no `RELEASE_APP_PRIVATE_KEY` and the org secret still exists
- **THEN** the jobs that read the key (`release-please`, `module-identity-advance`, and the `publish` jobs of `module-image.yml` and `module-deps.yml`) read the org secret and run as before, and none of them waits for a key that a caller must pass: no workflow that names the key declares a `workflow_call` trigger
