## Purpose
Limit what each GitHub Actions workflow in this repo can hold. Workflows declare least-privilege permissions explicitly. Only jobs in the main-only `release` Environment read the release App key. Publishing jobs never use the Actions cache. Code from the cascade, release-please, controller module bot and Dependabot heads never runs with a write token or OIDC. Code owners guard the release machinery.

## Requirements

### Requirement: Explicit least-privilege permissions in every workflow
Every workflow file under `.github/workflows/` SHALL declare a top-level `permissions:` block granting at most `contents: read`, and every job that needs more SHALL declare its own grant naming exactly the scopes its steps use. No workflow SHALL rely on the repository's default token permissions. A job whose steps act only with an App token SHALL grant nothing (`permissions: {}`).

#### Scenario: Read-only default token
- **WHEN** the repository's default workflow token is set to read-only
- **THEN** every workflow runs as before, because each declares its own permissions

#### Scenario: Workflow-level grant
- **WHEN** a workflow file's top-level `permissions:` is inspected
- **THEN** it is `{}` or `contents: read`

#### Scenario: Release-please holds no job token grant
- **WHEN** `release.yml`'s `release-please` job is inspected
- **THEN** it declares `permissions: {}` and acts only with the release App token it mints

### Requirement: No Actions cache in a publishing job
A job that publishes, signs or attests anything (a container image, a CUE module, a release asset) SHALL NOT restore or save the GitHub Actions cache: no `type=gha` cache in a Docker build, `cache: false` on `actions/setup-go`, and no `actions/cache`. Jobs that publish nothing MAY keep their caches, except in a workflow that also has a publishing job: `test-e2e.yml` and `image-pr.yml` use no cache at all, so the cascade wiring check's per-workflow no-cache rule can cover them.

#### Scenario: Release image built without the Actions cache
- **WHEN** `release.yml`'s `image-release` job builds the release image
- **THEN** its build step has no `cache-from` or `cache-to`

#### Scenario: E2E workflow holds no cache
- **WHEN** either job of `test-e2e.yml` sets up Go
- **THEN** `actions/setup-go` runs with `cache: false`

#### Scenario: Module publishing jobs skip the Go cache
- **WHEN** `release.yml`'s `publish-examples`, `publish-fixtures.yml` or `test-e2e.yml`'s `publish-fixtures` job sets up Go
- **THEN** `actions/setup-go` runs with `cache: false`

#### Scenario: Controller module release jobs skip the Go cache
- **WHEN** `release.yml`'s `module-identity-advance` (which later holds the release App key), `module-publish` or `module-manifest` job sets up Go
- **THEN** `actions/setup-go` runs with `cache: false`, and `module-image.yml` and `module-deps.yml` use no cache in any job

### Requirement: Tools installed at an exact version
Every workflow step that installs a tool SHALL name an exact version, never a floating range such as `3.x` or `latest`. A tool downloaded by a `run:` step SHALL be checked against a sha256 digest kept in this repo before it runs, and no downloaded script SHALL be piped into a shell. A tool action SHALL NOT receive the job token unless it needs it.

#### Scenario: Task installed at an exact version
- **WHEN** a workflow uses `go-task/setup-task`
- **THEN** its `version:` is an exact release such as `3.54.0`, and the step passes no `repo-token`

#### Scenario: kind and flux checked before they run
- **WHEN** `test-e2e.yml` installs `kind` and the `flux` CLI
- **THEN** it downloads the pinned release assets (`KIND_VERSION`, and `FLUX_VERSION` from `.tasks/flux.yaml`), checks each against its in-tree sha256 (`KIND_SHA256`, `FLUX_CLI_SHA256_LINUX_AMD64`), and pipes no install script into `bash`

### Requirement: Code owners on the release machinery
`.github/CODEOWNERS` SHALL name the owner (`@emil-jacero`) as the only code owner for `/.github/`, `/.tasks/`, `/Taskfile*.yml`, `/release-please-config.json`, `/.release-please-manifest.json`, `/.cascade-frozen`, `/hack/` (scripts that run in jobs holding write tokens or the release App key, `hack/controller-module/` included), `/.opm-cli-version` (the opm binary the publishing jobs install), and `/.opm-docs-version` and `/docs-kit.cue` (the signed docs publish).

#### Scenario: Workflow edit needs a code owner
- **WHEN** a pull request edits a file under `.github/workflows/`
- **THEN** GitHub requests review from the code owners listed for `/.github/`

#### Scenario: One code owner per path
- **WHEN** `.github/CODEOWNERS` is read
- **THEN** every path line names `@emil-jacero` and no other owner

### Requirement: Controller module bot PRs commit plain files only
The `publish` jobs of `module-image.yml` and `module-deps.yml` SHALL refuse a handed-over change tarball holding any member that is not a plain file or a directory, before extracting it. `hack/controller-module/bot-pr.sh` SHALL refuse a changed path that is a symlink or a hard link, and a staged change whose mode is anything but `100644` (an executable bit, a symlink or a gitlink), before it commits or pushes.

#### Scenario: A link member in the tarball is refused
- **WHEN** the module change tarball holds a symlink or hard link member under `modules/opm_controller/`
- **THEN** the publish job fails before extracting it, and no token-bearing step reads the link's target

#### Scenario: bot-pr.sh refuses a symlink, a hard link or a mode change
- **WHEN** the working tree under `modules/opm_controller/` holds a symlink, a hard link, or a file whose mode changed
- **THEN** `bot-pr.sh` exits non-zero naming the path or the mode change, and pushes nothing

### Requirement: Every job that reads the release App key runs in the release Environment
Every job that reads `secrets.RELEASE_APP_PRIVATE_KEY` SHALL declare `environment: release`, and no other job SHALL declare that Environment. Today those jobs are `release.yml`'s `release-please` and `module-identity-advance`, and the `publish` jobs of `module-image.yml` and `module-deps.yml`. Each of them SHALL be a job of a top-level run: no workflow that names the key SHALL declare a `workflow_call` trigger.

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

### Requirement: A write-scope pull_request job does not run for a bot head
A job triggered by `pull_request` that holds any write scope or `id-token: write` SHALL NOT run for a head named `deps/cascade` or starting with `release-please--`, `module/` or `dependabot/`.

#### Scenario: Cascade PR image build skipped
- **WHEN** a pull request from `deps/cascade` opens or updates
- **THEN** `image-pr.yml`'s job is skipped

#### Scenario: Dependabot and controller module bot PRs hold no write token
- **WHEN** a pull request from a `dependabot/*` or `module/*` head opens or updates
- **THEN** `image-pr.yml`'s job and `test-e2e.yml`'s `publish-fixtures` job are skipped

#### Scenario: Human PR e2e publishes in its own job
- **WHEN** a same-repo pull request from any other head opens or updates
- **THEN** `publish-fixtures` publishes the pre-release fixtures holding `packages: write`, and the `test-e2e` job pins them and runs the suite holding only read scopes, with a docker config built from its own read-only token

### Requirement: A job that runs bot-head code holds only read scopes
As in requirement "A write-scope pull_request job does not run for a bot head": The code on those heads comes from the release cascade, release-please, the controller module's bot (`module/deps`, `module/controller-image`, pushed with the release App's token) or Dependabot, and no human has reviewed it yet; a Dependabot `github-actions` bump runs a new upstream action release in the job itself. A job that runs such code SHALL hold only read scopes.

#### Scenario: Cascade PR e2e runs read-only
- **WHEN** a pull request from `deps/cascade` or `release-please--*` opens or updates
- **THEN** `test-e2e.yml`'s `publish-fixtures` job is skipped, and the `test-e2e` job runs the suite with `contents: read` and `packages: read`, without the pre-release pins or a GHCR credential

#### Scenario: E2E without a publish still runs the podinfo spec
- **WHEN** `test-e2e.yml`'s `publish-fixtures` job is skipped (a fork, or a `deps/cascade`, `release-please--*`, `module/*` or `dependabot/*` head)
- **THEN** the `test-e2e` job seeds a job-local registry from the tree, connects it to the kind network, sets `LOCAL_REGISTRY` so the controller resolves the fixtures from it, and the podinfo and redis specs run instead of skipping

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

### Requirement: The release key jobs run on the release branches only
The jobs that read the release App key SHALL run on `main` or `v1` only: `release.yml` on a push to either, the `publish` job of `module-image.yml` on `refs/heads/main` or `refs/heads/v1`, and the `publish` job of `module-deps.yml` on `refs/heads/main`.

#### Scenario: A dispatch from another branch
- **WHEN** `module-image.yml` is dispatched on a branch other than `main` and `v1`
- **THEN** its `publish` job is skipped
