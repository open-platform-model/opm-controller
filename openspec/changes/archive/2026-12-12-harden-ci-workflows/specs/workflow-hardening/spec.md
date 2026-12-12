# Spec Delta

## ADDED Requirements

### Requirement: The workflow scanner runs in the required job of every pull request and a finding fails it
`task workflows:scan` SHALL scan the workflows and the Dependabot config of a tree with the workflow scanner, offline, and SHALL fail on any finding. The required `Lint` job SHALL run it on the repository on every pull request and every push to `main`, after the tests of the scanner config.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: An action pinned by a tag is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow uses `actions/checkout` at a tag
- **THEN** the task fails, and its output names the audit `unpinned-uses` and the workflow file

#### Scenario: A dangerous trigger is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow, in a file not named `cascade-gates.yml`, runs on `pull_request_target`
- **THEN** the task fails, and its output names the audit `dangerous-triggers` and the workflow file

#### Scenario: A Dependabot entry with no cooldown is refused

- **WHEN** `task workflows:scan` scans a tree whose `.github/dependabot.yml` holds an entry with no `cooldown`
- **THEN** the task fails, and its output names the audit `dependabot-cooldown` and the file

#### Scenario: A checkout that stores its credential is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow uses `actions/checkout` at a commit SHA without `persist-credentials: false`
- **THEN** the task fails, and its output names the audit `artipacked` and the workflow file

#### Scenario: An App token with no named permission is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow uses `actions/create-github-app-token` with no `permission-<name>` input
- **THEN** the task fails, and its output names the audit `github-app` and the workflow file

#### Scenario: An expression in script text is refused

- **WHEN** `task workflows:scan` scans a tree whose workflow holds `${{ github.actor }}` in the script of a `run:` step
- **THEN** the task fails, and its output names the audit `template-injection` and the workflow file

#### Scenario: The repository has no finding

- **WHEN** `task workflows:scan` scans the repository
- **THEN** the task passes

#### Scenario: The required job installs the scanner and runs the scanner tests

- **WHEN** the `lint` job of `.github/workflows/lint.yml` is read
- **THEN** after the step "Verify the cascade wiring" it holds a step that runs `task workflows:scan:install` and, after that step, a step that runs `task workflows:scan:test`

#### Scenario: The required job scans the repository

- **WHEN** the `lint` job of `.github/workflows/lint.yml` is read
- **THEN** after the step that runs `task workflows:scan:test` it holds a step that runs `task workflows:scan`

### Requirement: The workflow scanner is pinned in one task file and checked before it runs
`.tasks/workflows.yaml` SHALL hold the one pin of the workflow scanner: its exact version, and the sha256 of its release archive for linux amd64. `task workflows:scan:install` SHALL download that archive and SHALL refuse it, before it extracts anything, when its sha256 differs from the pin. `task workflows:scan` SHALL refuse to scan when the scanner on `PATH` is not the pinned version.
**Source**: the requirement "Tools installed at an exact version" of this capability.

#### Scenario: The downloaded archive matches the pin

- **WHEN** `task workflows:scan:install` gets an archive whose sha256 equals the pin
- **THEN** the task passes, and the target folder holds the scanner binary

#### Scenario: The downloaded archive does not match the pin

- **WHEN** `task workflows:scan:install` gets an archive whose sha256 differs from the pin
- **THEN** the task fails, and the target folder holds no scanner binary

#### Scenario: The scanner on PATH is another version

- **WHEN** `task workflows:scan` runs and the scanner on `PATH` reports another version than the pin
- **THEN** the task fails before it scans, and its message names `task workflows:scan:install`

### Requirement: Every scanner exception stands in one config file with its reason
`.github/zizmor.yml` SHALL hold every exception of the workflow scanner, each with its reason in a comment, and no workflow SHALL carry an ignore comment of the scanner. It SHALL hold exactly two: a `uses:` of `open-platform-model/docs-kit` may name a ref that is not a commit SHA, and `cascade-gates.yml` may run on `pull_request_target`.
**Source**: the owner's decision of 2026-12-11 on the docs-kit pin, and the requirement on the docs-kit pins in `docs-bundle`; the requirement on `cascade-gates.yml` in `cascade-receiver`.

#### Scenario: The docs-kit workflow at a release tag is accepted

- **WHEN** `task workflows:scan` scans a tree whose workflow calls `open-platform-model/docs-kit/.github/workflows/publish.yml` at a release tag
- **THEN** the task passes

#### Scenario: The cascade gates trigger is accepted

- **WHEN** `task workflows:scan` scans a tree whose workflow file `cascade-gates.yml` runs on `pull_request_target`
- **THEN** the task passes

#### Scenario: The config holds no other exception

- **WHEN** `.github/zizmor.yml` is read
- **THEN** its rules are the pin policy `ref-pin` for `open-platform-model/docs-kit/*` and the ignore of `dangerous-triggers` for `cascade-gates.yml`, and nothing else

#### Scenario: No workflow carries an ignore comment

- **WHEN** the files under `.github/workflows/` are searched for `zizmor: ignore`
- **THEN** no line matches

### Requirement: A checkout stores no credential, and a bot job pushes with a token that its step names
Every step of a workflow that uses `actions/checkout` SHALL set `persist-credentials: false`. The `publish` jobs of `module-image.yml` and `module-deps.yml` SHALL check out with no `token` input, and SHALL give the release App token only to the step that runs `hack/controller-module/bot-pr.sh`: as `GH_TOKEN`, and inside the push address `PUSH_REMOTE`. `bot-pr.sh` SHALL push to `PUSH_REMOTE` when it is set and to its fetch remote otherwise, and SHALL fetch only from its fetch remote.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: No checkout stores its credential

- **WHEN** the files under `.github/workflows/` are read
- **THEN** every step that uses `actions/checkout` holds the input `persist-credentials: false`

#### Scenario: A bot job checks out without the App token

- **WHEN** the `publish` jobs of `module-image.yml` and `module-deps.yml` are read
- **THEN** no checkout step of them holds a `token` input, and the step that runs `bot-pr.sh` sets `PUSH_REMOTE` to `https://x-access-token:<the App token>@github.com/<the repository>.git`

#### Scenario: A new branch goes to the push target

- **WHEN** `bot-pr.sh` runs with `PUSH_REMOTE` set, in a clone whose fetch remote refuses a push, and the branch does not exist
- **THEN** the script exits 0, and the repository at `PUSH_REMOTE` holds the branch with the change

#### Scenario: A bot-only branch is rebuilt through the push target

- **WHEN** `bot-pr.sh` runs with `PUSH_REMOTE` set, in a clone whose fetch remote refuses a push, and the branch holds only bot commits on an older `main`
- **THEN** the script exits 0, and the branch at `PUSH_REMOTE` is one bot commit on the new `main`

#### Scenario: No push target is set

- **WHEN** `bot-pr.sh` runs with no `PUSH_REMOTE`
- **THEN** it pushes to its fetch remote

#### Scenario: The push target refuses the push

- **WHEN** `bot-pr.sh` runs with a `PUSH_REMOTE` that cannot be pushed to
- **THEN** the script exits non-zero, and it opens or edits no pull request

### Requirement: A release App token names the permissions it uses
Every step that uses `actions/create-github-app-token` SHALL name its permissions with `permission-<name>` inputs and SHALL name no other permission: `contents: write` and `pull-requests: write` in the `release-please` job of `release.yml` and in the `publish` jobs of `module-image.yml` and `module-deps.yml`, and `contents: write` only in the `module-identity-advance` job of `release.yml`. No such step SHALL name an `owner` or `repositories` input, so each token is for this repository only.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: Each App token names exactly its permissions

- **WHEN** the steps that use `actions/create-github-app-token` are read
- **THEN** there are four; three hold `permission-contents: write` and `permission-pull-requests: write` and no other `permission-` input, and the one of `module-identity-advance` holds `permission-contents: write` and no other `permission-` input

#### Scenario: No App token reaches another repository

- **WHEN** the steps that use `actions/create-github-app-token` are read
- **THEN** none holds an `owner` input or a `repositories` input

### Requirement: A registry login passes its token and its user through the environment
A `run:` step that calls `docker login` SHALL hold no `${{ }}` expression in its script. The token, the user and the registry SHALL reach the script as environment variables.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: No login script holds an expression

- **WHEN** the `run:` steps under `.github/workflows/` whose script calls `docker login` are read
- **THEN** there is at least one, and no script of them holds `${{`

### Requirement: An image of a workflow service or of the Dockerfile is named by tag and digest
Every `image:` of a `services:` or `container:` entry of a workflow, and every `FROM` line of `Dockerfile`, SHALL name its image with a tag and a `sha256` digest, as `<name>:<tag>@sha256:<64 hex digits>`. The digest SHALL be the digest of the multi-platform index of that tag.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: A workflow service image holds a digest

- **WHEN** the `services:` and `container:` entries under `.github/workflows/` are read
- **THEN** there is at least one image, and each has the form `<name>:<tag>@sha256:<64 hex digits>`

#### Scenario: A Dockerfile image holds a digest

- **WHEN** the `FROM` lines of `Dockerfile` are read
- **THEN** there is at least one, and the image of each has the form `<name>:<tag>@sha256:<64 hex digits>`

### Requirement: Dependabot waits seven days on Go modules and on the Dockerfile images
`.github/dependabot.yml` SHALL give the `gomod` entry a cooldown of 7 days. It SHALL hold a `docker` entry for the root folder, with a weekly schedule, a cooldown of 7 days and the commit prefix `build`, so that a move of a base image releases nothing by itself.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: The Go module entry has a cooldown

- **WHEN** `.github/dependabot.yml` is read
- **THEN** the `gomod` entry holds `cooldown` with `default-days: 7`

#### Scenario: The docker entry keeps the Dockerfile images up to date

- **WHEN** `.github/dependabot.yml` is read
- **THEN** it holds one `docker` entry, with the directory `/`, a weekly schedule, `cooldown` with `default-days: 7`, and the commit prefix `build`

### Requirement: The devcontainer image names the Go version of go.mod
`.devcontainer/devcontainer.json` SHALL name the image `golang:<version>`, where `<version>` is the version of the `go` line of `go.mod`.
**Source**: the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: The devcontainer follows go.mod

- **WHEN** `.devcontainer/devcontainer.json` and `go.mod` are read
- **THEN** the image of the devcontainer is `golang:` followed by the version of the `go` line

## MODIFIED Requirements

### Requirement: Every job that reads the release App key runs in the release Environment
Every job that reads `secrets.RELEASE_APP_PRIVATE_KEY` SHALL declare `environment: release`, and no other job SHALL declare that Environment. Today those jobs are `release.yml`'s `release-please` and `module-identity-advance` (on a push to `main`), and the `publish` jobs of `module-image.yml` and `module-deps.yml` (which run only on `refs/heads/main`). Each of them SHALL be a job of a top-level run: no workflow that names the key SHALL declare a `workflow_call` trigger.

#### Scenario: Every key reader runs in the release Environment
- **WHEN** `.github/workflows/` is searched for `RELEASE_APP_PRIVATE_KEY`
- **THEN** every job that names it declares `environment: release`, and no other job declares `release`

#### Scenario: Key not yet moved
- **WHEN** Environment `release` has no `RELEASE_APP_PRIVATE_KEY` and the org secret still exists
- **THEN** the jobs that read the key (`release-please`, `module-identity-advance`, and the `publish` jobs of `module-image.yml` and `module-deps.yml`) read the org secret and run as before, and none of them waits for a key that a caller must pass: no workflow that names the key declares a `workflow_call` trigger

### Requirement: A reusable-workflow call does not pass the release App key
As in requirement "Every job that reads the release App key runs in the release Environment": A reusable-workflow call SHALL NOT pass the key through `secrets:` (nor `secrets: inherit`): a calling job cannot declare an Environment. A job that reads the key SHALL NOT be reached through a call either: GitHub gives a called job no Environment secret that its caller does not pass. So `module-image.yml` SHALL declare no `workflow_call` trigger, and `release.yml` starts it by dispatch.

#### Scenario: Module image PR call passes no key
- **WHEN** `release.yml`'s `module-image-pr` job is read
- **THEN** it has no `uses:` key and no `secrets:` key, and no job of any workflow calls `module-image.yml`

#### Scenario: The module image workflow cannot be called
- **WHEN** the triggers of `module-image.yml` are read
- **THEN** the only trigger is `workflow_dispatch`, with the required input `tag`
