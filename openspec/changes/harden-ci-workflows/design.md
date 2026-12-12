# Design

## Context

See `proposal.md` for the motivation. The state of `main` that shapes the design:

- The first real scanner run on the workflows reports 29 findings (`evidence/01-scanner-run/README.md`): 16 checkouts that store their credential, 4 release App tokens with no named permission, 4 calls of the docs-kit `publish.yml` by tag, 2 expressions in the script of a login step, the trigger of `cascade-gates.yml`, no cooldown on the `gomod` entry of `dependabot.yml`, and the local path of the module image call.
- `main` requires two checks, `Lint` and `OpenSpec`. Both are jobs of `lint.yml`.
- The `Lint` job already holds the offline checks of the workflow files as steps: the wiring check, the script tests, the docs-kit pin check and the lint config check. The wiring config allows only pinned actions before the step "Verify the cascade wiring".
- The wiring check script is a byte copy of the script of the `.github` repository. CI compares the bytes, so this repo cannot change what the check accepts.
- The requirement "Tools installed at an exact version" asks for a sha256 kept in this repo for every tool that a `run:` step downloads.
- No Go test reads a workflow file. The repo tests its scripts with shell tests that a task runs (`hack/controller-module/test-*.sh`, `.github/scripts/lint-config-check-test.sh`).
- `.github/`, `.tasks/`, `hack/`, the Taskfiles and `.custom-gcl.yml` need a code owner review.
- The repository is public. A git fetch or `ls-remote` of it, and of the other repositories of the organization, needs no credential.

No API type and no reconcile phase (Source, Render, Apply, Prune, Status) is touched. The change holds no Go code and no Kubernetes manifest.

## Goals / Non-Goals

**Goals:**

- The scan of the repository reports no finding, and a required check fails when one comes back.
- Every exception is written once, with its reason, in a file that the scanner reads.
- The same task runs the scan in CI and on a developer machine.
- A controller release starts the module image run without a dispatch by hand, and only a job in the Environment `release` names the release App key.
- No file of a checkout holds a token, and no release App token holds a permission that its job does not use.
- The task names, the config layout and the CI steps equal the ones of the library repository, so that one form serves every repo of the hardening pass.

**Non-Goals:**

- The stricter levels of the scanner. The pedantic level adds 23 findings: 21 of low severity on permission comments, concurrency groups and expressions, and 2 on the images by tag, which a test of the files holds instead.
- The audits that need the GitHub API.
- A wait of the release run for the module image run.
- The `--privileged` flag of the devcontainer. The road to 1.0.0 places it after the stable release.
- The registry image of the local tasks (`REGISTRY_IMAGE` in `Taskfile.yml`). It runs on a developer machine, not in a workflow.
- A change of `cascade-gates.yml` or of any docs-kit pin.

## Research & Decisions

The decisions stand in `decisions.md`. This section holds what the research found.

### The scanner on today's tree

**Context**: The list of findings came from reading the workflows. Nobody had run the scanner on this repo.
**Explored**: zizmor 1.33.1, offline, at its three levels of strictness: `evidence/01-scanner-run/README.md`.
**Finding**: 29 findings at the default level. The local path of the module image call was not on the list; the audit is newer than the list. The default level does not report an image that is named by tag, and the scanner does not read the `Dockerfile`, `.custom-gcl.yml` or the devcontainer. So four items of the list need a test of their own.

### Why the module image job got no key

**Context**: The job failed when a release called `module-image.yml`, and passed when the workflow was dispatched. The spec says that the called job reads the key of its Environment by itself.
**Explored**: The failed run, the Environment and its secret, and the GitHub docs on reusable workflows: `evidence/04-outside-facts/README.md`.
**Finding**: The key stood in the Environment `release` when the job failed. GitHub gives a called job the secret of its Environment only when the caller passes it by name or inherits. A secret that is not passed is an empty string, and the run shows no error. The spec states a reading that GitHub does not follow.

### The repair of the docs against the wiring check

**Context**: The GitHub docs give a repair: the caller passes the key by name, and the called job declares the Environment.
**Explored**: Both repairs on a throwaway copy of the tree, with the wiring check: `evidence/02-fixed-tree/README.md`.
**Finding**: The wiring check refuses the repair of the docs. It counts the calling job as a reader of the key, and a calling job cannot declare the Environment. With the release job starting `module-image.yml` by dispatch and `workflow_call` gone, the wiring check passes and the scanner reports nothing. A dispatch that the workflow token sends does start a run: the GitHub docs name `workflow_dispatch` as an exception to the rule that the token starts no run.

### The proposed edits on a copy of the tree

**Context**: The design rests on how the scanner reads its config, on what the wiring check accepts and on how `bot-pr.sh` pushes.
**Explored**: The config, the fixes, the three tasks in an included task file, the three CI steps and a push target for `bot-pr.sh`, on a throwaway copy: `evidence/02-fixed-tree/README.md`.
**Finding**: With the config and the fixes the scan reports nothing. A scan of the repository root does not read a workflow in a nested `testdata` folder, and a scan of such a folder uses the config of the root, so fixture trees inside the repo work. The wiring check passes with the three steps after "docs-kit pins agree". The install task refuses a wrong archive before it extracts. `bot-pr.sh` with a push target passes its eight existing cases, and pushes through the target when its fetch remote refuses a push.

### Jobs that use git after a checkout

**Context**: A checkout that stores no credential leaves later git commands without one.
**Explored**: Every git network command in the workflows and in the scripts that they run: `evidence/04-outside-facts/README.md`.
**Finding**: Four places. `bot-pr.sh` fetches and pushes in the two bot jobs. Two release jobs fetch one ref of `origin`. The release pin check reads the tags of other repositories of the organization. The job that advances the module identity already pushes with a token in the address. The fetches work with no credential, because the repositories are public. Only the push of the bot jobs needs the token.

### What the release App tokens are used for

**Context**: A token with no named permission holds every permission of the App: contents, pull requests and issues.
**Explored**: The four jobs, the App token action and the library repository: `evidence/04-outside-facts/README.md`.
**Finding**: The action gives a token for the current repository only when no owner is named, so the four tokens are already held to this repo. The library has run release-please with contents and pull requests only since 2026-10-04, and has released with it. The identity job makes one push. The bot jobs make one push and call the pull request API.

### Dependabot and images

**Context**: An image by digest needs something that moves the digest.
**Explored**: The Dependabot docs and the source of its `docker` ecosystem: `evidence/04-outside-facts/README.md`.
**Finding**: The `docker` ecosystem reads Dockerfiles and Kubernetes manifests, and it reads a tag with a digest. It does not read a workflow file. So Dependabot moves the two images of the `Dockerfile`, and the registry image of the two workflow services moves by hand. Not read: whether its parser accepts a `FROM` line that holds `--platform` before the image.

### The scanner as a new tool

**Context**: The scanner is new to the repo.
**Explored**: The library check and a read of the project: `evidence/03-library-check-zizmor/`.
**Finding**: No flag. MIT licence, releases since 2024-10-27, no vulnerability known to OSV. One advisory of the project concerns debug logging of a token, and this change gives the scanner no token.

## Decisions

The decisions of this change stand in `decisions.md`.

## The form in files

A new task file, `.tasks/workflows.yaml`, holds the pin and three tasks. `Taskfile.yml` includes it under the name `workflows`, so the tasks are `workflows:scan:install`, `workflows:scan` and `workflows:scan:test`:

```yaml
vars:
  ZIZMOR_VERSION: 1.33.1
  # sha256 of zizmor-x86_64-unknown-linux-gnu.tar.gz of that release. A value
  # on the command line takes its place for one call (the tests use it).
  ZIZMOR_SHA256: '{{.ZIZMOR_SHA256 | default "3e6a301c7a820a2501915f5a9de8c0486da82bdec7965f068477538a98743d43"}}'

tasks:
  scan:install:
    desc: Install zizmor at ZIZMOR_VERSION into DIR (linux amd64), checked against ZIZMOR_SHA256 before anything from it runs
    requires:
      vars: [DIR]
    cmds:
      - |
        set -eu
        name=zizmor-x86_64-unknown-linux-gnu.tar.gz
        mkdir -p "{{.DIR}}"
        curl -sSfL --proto '=https' --tlsv1.2 -o "{{.DIR}}/$name" \
          "https://github.com/zizmorcore/zizmor/releases/download/v{{.ZIZMOR_VERSION}}/$name"
        echo "{{.ZIZMOR_SHA256}}  {{.DIR}}/$name" | sha256sum -c -
        tar -xzf "{{.DIR}}/$name" -C "{{.DIR}}" zizmor

  scan:
    desc: Scan the workflows and the Dependabot config with zizmor at ZIZMOR_VERSION, offline (DIR=<tree> scans another tree under .github/zizmor.yml)
    vars:
      DIR: '{{.DIR | default "."}}'
    preconditions:
      - sh: test "$(zizmor --version)" = "zizmor {{.ZIZMOR_VERSION}}"
        msg: "zizmor is not {{.ZIZMOR_VERSION}} on PATH: run `task workflows:scan:install DIR=<a folder on PATH>` (linux amd64), or install that version"
    cmds:
      - zizmor --offline --no-progress "{{.DIR}}"

  scan:test:
    desc: Test .github/zizmor.yml, the scan and install tasks and the workflow files (offline)
    cmds:
      - bash .tasks/workflows-scan-test.sh
```

The scanner config, `.github/zizmor.yml`:

```yaml
rules:
  unpinned-uses:
    config:
      policies:
        # docs-kit's publish.yml is pinned by docs-kit release tag, never a
        # SHA (docs-bundle spec): the signing certificate of a docs bundle
        # names the workflow at that ref, and the site trusts only docs-kit's
        # v* tags. The org ruleset tags-immutable refuses a moved or
        # re-created tag. Every other action keeps the default, a full commit SHA.
        "open-platform-model/docs-kit/*": ref-pin
  dangerous-triggers:
    ignore:
      # cascade-gates.yml runs on pull_request_target by the cascade-receiver
      # spec: it checks out no code, and the wiring check holds its triggers,
      # grants and jobs to one fixed shape.
      - cascade-gates.yml
```

The steps of the `lint` job in `.github/workflows/lint.yml`, after "docs-kit pins agree". The third one comes with the last slice:

```yaml
      - name: Install the pinned workflow scanner
        run: |
          task workflows:scan:install DIR="$RUNNER_TEMP/zizmor"
          echo "$RUNNER_TEMP/zizmor" >> "$GITHUB_PATH"

      - name: Workflow scanner tests
        run: task workflows:scan:test

      - name: Scan the workflows
        run: task workflows:scan
```

Every checkout gets `persist-credentials: false`. The `publish` job of `module-image.yml`, and the one of `module-deps.yml` in the same form:

```yaml
      - name: Mint the release App token
        id: app-token
        uses: actions/create-github-app-token@<sha> # as today
        with:
          client-id: ${{ vars.RELEASE_APP_CLIENT_ID }}
          private-key: ${{ secrets.RELEASE_APP_PRIVATE_KEY }}
          permission-contents: write
          permission-pull-requests: write

      - name: Clone main
        uses: actions/checkout@<sha> # as today
        with:
          ref: main
          fetch-depth: 0
          persist-credentials: false

      - name: Push module/controller-image and open or update its PR
        env:
          GH_TOKEN: ${{ steps.app-token.outputs.token }}
          GH_REPO: ${{ github.repository }}
          PUSH_REMOTE: https://x-access-token:${{ steps.app-token.outputs.token }}@github.com/${{ github.repository }}.git
          # the other variables and the script stay as today
```

`bot-pr.sh` reads `PUSH_REMOTE`, with the fetch remote as its default, and names it in its three `git push` lines. Its fetches and its ref names keep `REMOTE`:

```sh
REMOTE=${REMOTE:-origin}
PUSH_REMOTE=${PUSH_REMOTE:-$REMOTE}
```

The `release-please` step gets the same two `permission-` inputs. The step of `module-identity-advance` gets `permission-contents: write` only.

The job of `release.yml` that starts the module image run. It keeps its name `module-image-pr`, so the rule on the jobs that depend on `publish-release` stays true:

```yaml
  module-image-pr:
    name: Start the controller module image PR run
    needs: [release-please, publish-release]
    if: needs.release-please.outputs.release_created == 'true'
    runs-on: ubuntu-latest
    timeout-minutes: 5
    permissions:
      actions: write # start module-image.yml
    steps:
      - name: Start the module image workflow for the release tag
        env:
          GH_TOKEN: ${{ github.token }}
          GH_REPO: ${{ github.repository }}
          TAG: ${{ needs.release-please.outputs.tag_name }}
        run: gh workflow run module-image.yml --ref main -f "tag=${TAG}"
```

`module-image.yml` loses its `workflow_call` trigger. Its `publish` job already runs only on `refs/heads/main`, which a dispatch on `main` gives it.

The login steps of `release.yml` and `publish-fixtures.yml`:

```yaml
        env:
          GHCR_TOKEN: ${{ secrets.GITHUB_TOKEN }}
        run: echo "${GHCR_TOKEN}" | docker login "${REGISTRY}" -u "${GITHUB_ACTOR}" --password-stdin
```

`publish-fixtures.yml` names `ghcr.io` in place of `"${REGISTRY}"`, as today.

The images, each with the index digest that its tag has on the day of the build:

```text
Dockerfile:                 FROM --platform=$BUILDPLATFORM golang:1.27.3@sha256:<digest> AS builder
Dockerfile:                 FROM gcr.io/distroless/static:nonroot@sha256:<digest>
test.yml and release.yml:   image: registry:2@sha256:<digest>
```

The new entry of `.github/dependabot.yml`, and two lines (`cooldown`, `default-days: 7`) in the `gomod` entry:

```yaml
  - package-ecosystem: "docker"
    directory: "/"
    schedule:
      interval: "weekly"
    cooldown:
      default-days: 7
    commit-message:
      prefix: "build"
```

`.custom-gcl.yml` names `version: v0.11.0` for the plugin `sigs.k8s.io/logtools`. The lint config check gets one more rule: every plugin of that file names a version of the form `vX.Y.Z`. `.devcontainer/devcontainer.json` names `golang:1.27.3`.

The tests are shell tests in the form of the repo. One new script, `.tasks/workflows-scan-test.sh`, calls the tasks on fixture trees under `.tasks/workflows-scan/testdata/` (one folder for each case, each with its own `.github/` folder), and reads the workflow and config files with the `yq` of the runner, as the wiring check does. For the install it puts a stand-in for `curl` on `PATH`. The cases of the bot script go into `hack/controller-module/test-bot-pr.sh`, and the cases of the plugin version into `.github/scripts/lint-config-check-test.sh`.

## Risks / Trade-offs

- [The dispatch from the release run does not start the module image run, or its `publish` job gets no key] → The dispatch by hand is the path that passed twice, and the GitHub docs say that a dispatch of the workflow token starts a run. If it fails, the release is already published, and `gh workflow run module-image.yml -f tag=<tag>` by hand recovers the run, as today.
- [A failed module image run no longer turns the release run red] → The run shows as a failed run of the workflow "Controller module image PR", and the next module release would not move the controller. `references/release-units.md` says where to look after a release. A wait in the release run is a later change if the owner wants it.
- [The job that starts the run holds `actions: write`, which can start any workflow that accepts a dispatch and cancel any run] → The job has one step with a fixed command, no checkout and no action, and the tag reaches it through the environment. The wiring check and a test hold its shape.
- [A release App token lacks a permission that a job needs] → The step that makes the call fails with the status of GitHub, and the fix is one more `permission-` input with a delta of the spec. The library shows release-please with the same two permissions.
- [The token stands in the address of a `git push`] → The same form is in use in `module-identity-advance`. GitHub masks the token in the log, and no file of the checkout holds it.
- [The repository turns private] → The fetches without a credential fail with a clear error of git. The fix is a credential for those steps.
- [The download of the scanner fails and stops the `Lint` job before the linter runs] → The step fails with the download error as its last lines. A rerun of the job is the remedy. The linter of the same job is installed from the network too.
- [A bump of the scanner reports new findings on an unchanged tree] → The pin moves only by a hand-made pull request, which then carries the fixes or the new exceptions with a spec delta.
- [The pin policy accepts any ref of docs-kit, a branch included] → `task docs:pins:check` holds every docs-kit ref to the release tag of `.opm-docs-version`, in the same job.
- [The ignore for `cascade-gates.yml` goes by file name] → The wiring check holds the triggers of that file to one fixed value.
- [Dependabot does not read the `FROM` line with `--platform`, or proposes a Go image that is newer than `go.mod`] → Then the builder image moves by hand, as the registry image does. A newer Go image builds an older `go` line.
- [The registry image of the workflow services gets old] → It is the test registry of two jobs. A person moves its digest; nothing reminds them.
- [The scan is not part of `task check:commit`] → A developer who edits a workflow runs `task workflows:scan` by hand, as `task cascade:wiring:check` today. `AGENTS.md` names both, and CI runs them on every pull request.
- [The test lock of the build covers the fixture trees, which match the test file patterns of the repo, and not the shell test scripts] → The scripts are short, and a review of the pull request reads them.
- [An offline scan does not see an action with a known vulnerability] → Dependabot alerts watch for those. The scan stays the same on the same tree.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| The workflow scan | `task workflows:scan`, on fixture trees and on the repository | A rule that stops refusing, an exception that stops holding, a finding in the repository, a scan with a scanner of another version | The audits that need the GitHub API; the stricter levels of the scanner; an image by tag | The scanner: the real binary at the pinned version, with no network |
| The scanner install | `task workflows:scan:install`, with a stand-in for the download | An archive that differs from the pin and is still extracted; a matching archive that leaves no binary | That the real download works, and that the pinned sha256 is the one of the real release | The GitHub release of the scanner: a stand-in for `curl` that hands over a prepared archive |
| The workflow and config files | The files, read as YAML and as text: the workflows, `.github/dependabot.yml`, `.github/zizmor.yml`, `Dockerfile`, `.devcontainer/devcontainer.json`, `go.mod`; and the wiring check, for the jobs that read the release App key | A removed or moved scan step, a checkout that stores its credential, a bot checkout with the App token, an App token with other permissions, a call of the module image workflow, another shape of the job that starts its run, an expression in a login script, an image with no digest, a Dependabot entry that is missing or has no cooldown, another exception in the config, a devcontainer on another Go version | That GitHub runs the files as written; that a digest is the one of the tag | None |
| The bot pull request script | `hack/controller-module/bot-pr.sh`, against a scratch origin on disk and a stand-in for `gh` | A push that goes to the fetch remote although a push target is set, a rebuild that loses its lease on the push target, a pull request call after a failed push | That GitHub accepts the token in the address | GitHub: a bare git repository on disk and a stand-in for `gh` |
| The lint config check | `.github/scripts/lint-config-check.sh`, on a copy of the tree for each defect | A plugin of the linter build at `latest` or with no version | That the named version of the plugin exists | The linter: the real binary that the `Lint` job installed, with no network |
| What GitHub runs | Not proven by a test | Nothing | That a dispatch from the release run starts the module image run and its job gets the key; that the App tokens with fewer permissions are enough; that a bot job pushes with the token in the address; that the fetches work with no stored credential. No test of the repo can start a workflow. The pull request of this change shows the `Lint` job in a real run, and the next controller release shows the rest. | GitHub Actions: the real thing, seen only in a run |

## Interface sheet

Settled at Program design.

### The workflow scan

- **Names:** `task workflows:scan`, with the optional variable `DIR=<tree>`. `task workflows:scan:test`. The config file `.github/zizmor.yml`. The pin `ZIZMOR_VERSION` in `.tasks/workflows.yaml`.
- **What a caller must know:**
  - `DIR` is the tree to scan, by default the repository. The scan reads `.github/workflows/` and `.github/dependabot.yml` of that tree. A tree inside the repository is scanned under the config of the repository.
  - The scan needs the scanner at the pinned version on `PATH`, and no network and no token.
  - Result: the task passes when the scan reports no finding.
  - Error: the task fails when the scan reports a finding. The output holds, for each finding, its audit in square brackets (`[unpinned-uses]`) and the file with its line.
  - Error: the task fails before it scans when the scanner on `PATH` is not the pinned version. The message names `task workflows:scan:install`.
  - `task workflows:scan:test` is the test runner of this part and of the workflow and config files. It prints one line for each case, and it needs the pinned scanner on `PATH` and the `yq` of the runner.
- **What it hides:** the command line of the scanner, its level of strictness, and how it finds its config.

### The scanner install

- **Names:** `task workflows:scan:install DIR=<folder>`. The pin `ZIZMOR_VERSION` and `ZIZMOR_SHA256` in `.tasks/workflows.yaml`.
- **What a caller must know:**
  - `DIR` is required. The task needs the network, and it installs the linux amd64 binary.
  - Result: the task passes, and `<folder>/zizmor` is the scanner. The caller puts the folder on `PATH`.
  - Error: the task fails when the sha256 of the downloaded archive differs from the pin. Nothing is extracted.
  - A value of `ZIZMOR_SHA256` on the command line of the task takes the place of the pin for that call. The tests use it.
- **What it hides:** the name of the archive, the address of the release and the order of download, check and extract.

### The workflow and config files

- **Names:**
  - `.github/workflows/lint.yml`, job `lint`: after the step "Verify the cascade wiring", one step that runs `task workflows:scan:install`, then one that runs `task workflows:scan:test`, then one that runs `task workflows:scan`.
  - Every file under `.github/workflows/`: each step that uses `actions/checkout` holds `with.persist-credentials: false`; no line holds `zizmor: ignore`; no `run:` script that calls `docker login` holds `${{`; each `image` of a `services` or `container` entry has the form `<name>:<tag>@sha256:<64 hex digits>`.
  - Each step that uses `actions/create-github-app-token`: the inputs `client-id`, `private-key` and its `permission-` inputs, and no `owner` or `repositories` input. `permission-contents: write` and `permission-pull-requests: write` in `release.yml` job `release-please`, `module-image.yml` job `publish` and `module-deps.yml` job `publish`; `permission-contents: write` alone in `release.yml` job `module-identity-advance`.
  - `module-image.yml` and `module-deps.yml`, job `publish`: no checkout step holds a `token` input; the step that runs `bot-pr.sh` holds `env.GH_TOKEN` and `env.PUSH_REMOTE`, both from the output `token` of the App token step, and `PUSH_REMOTE` is `https://x-access-token:<token>@github.com/<repository>.git`.
  - `module-image.yml`: `on` holds only `workflow_dispatch`, with the required input `tag`.
  - `release.yml`, job `module-image-pr`: `needs` is `release-please` and `publish-release`; `if` asks for a created release; `permissions` is `actions: write` only; no `uses` and no `secrets`; one step, which runs `gh workflow run module-image.yml --ref main -f "tag=${TAG}"` with `env.TAG` from the tag of the release and `env.GH_TOKEN` from the workflow token. No job of any workflow names `module-image.yml` in a `uses`.
  - No workflow that names `RELEASE_APP_PRIVATE_KEY` holds a `workflow_call` trigger. The wiring check holds every job that names the key to `environment: release`.
  - `.github/dependabot.yml`: the `gomod` entry holds `cooldown.default-days: 7`; one `docker` entry holds `directory: "/"`, `schedule.interval: weekly`, `cooldown.default-days: 7` and `commit-message.prefix: build`.
  - `.github/zizmor.yml`: `rules.unpinned-uses.config.policies` holds `open-platform-model/docs-kit/*: ref-pin`, and `rules.dangerous-triggers.ignore` holds `cascade-gates.yml`.
  - `Dockerfile`: the image of each `FROM` line has the form `<name>:<tag>@sha256:<64 hex digits>`.
  - `.devcontainer/devcontainer.json`: `image` is `golang:` followed by the version of the `go` line of `go.mod`.
- **What a caller must know:** GitHub, Dependabot, docker and the scanner read these keys. A new exception is a new line in `.github/zizmor.yml` together with a delta of the requirement on scanner exceptions. A new permission of an App token is a new input together with a delta of the requirement on those permissions.
- **What it hides:** the names of the steps and the comments in the files.

### The bot pull request script

- **Names:** `hack/controller-module/bot-pr.sh <branch> <title> <body file>`. The new variable `PUSH_REMOTE`. The variables of today: `REMOTE`, `BASE`, `GH_REPO`, `BOT_NAME`, `BOT_EMAIL`, `GH`.
- **What a caller must know:**
  - `PUSH_REMOTE` is where the script pushes the branch: the name of a remote, a path or an address. With none, it is the fetch remote, `REMOTE`.
  - The script fetches `BASE` and the branch from `REMOTE` only. The checkout needs no stored credential when `REMOTE` can be read without one.
  - Result: the script exits 0, the branch at `PUSH_REMOTE` holds the change, and the pull request is created or edited through `GH`.
  - Result: a branch that holds only bot commits is rebuilt from `BASE`, with a lease on the commit that the fetch saw.
  - Error: the script exits non-zero when the push fails, and makes no pull request call.
- **What it hides:** the three ways of the push (create, rebuild, extend), the lease, and the refusal of links and mode changes.

### The lint config check

- **Names:** `task dev:lint:config`, which runs `.github/scripts/lint-config-check.sh`. `task dev:lint:config:test`. The key `plugins[].version` of `.custom-gcl.yml`.
- **What a caller must know:**
  - Result: the check passes when every plugin of `.custom-gcl.yml` names a version of the form `vX.Y.Z`, and every rule of today holds.
  - Error: the check exits non-zero for a plugin whose version is `latest`, a branch or missing. It prints one line that names the module of the plugin.
- **What it hides:** how the check reads the plugin list.

## Libraries

Settled at Program design.

- cargo `zizmor` 1.33.1, new: `evidence/03-library-check-zizmor/sheet.md`. The change runs the release binary of that version from the GitHub project of the tool, checked against a committed sha256. It builds nothing from the crate.
- go `sigs.k8s.io/logtools` v0.11.0, a fixed version of a plugin that the lint job builds today at `latest`: the same version as `latest` on 2026-12-12 (`evidence/04-outside-facts/README.md`). It was not checked with the library check: the repo already uses it, and the change moves it to no other version.

## Docs

Settled at Slices and tests.

### New

- What the workflow scan is, how to install the scanner, what a red scan step means, and how an exception is added (a line in `.github/zizmor.yml` with its reason and a delta of the spec): a new section of `references/testing-and-lint.md`.
- The tasks `workflows:scan`, `workflows:scan:test` and `workflows:scan:install`: the commands table of `AGENTS.md`, beside `task cascade:wiring:check`.
- How the plugin version of the linter build moves: `references/testing-and-lint.md`, the section on moving the linter version.
- How the digest of an image moves (Dependabot for the `Dockerfile`, by hand for the registry image of the workflow services): `references/testing-and-lint.md`.

### Changed

- A controller release starts a run of `module-image.yml`; the release run does not wait for it, and a failed run shows under the module image workflow. Search for `module-image` in `references/release-units.md`, `references/release-cascade.md` and the header comments of `module-image.yml` and `release.yml`.
- No reusable call reaches a job that reads the release App key; a called job does not read the key by itself. Search for `reusable call` and `reads the Environment secret itself` in `references/release-cascade.md`.
- No checkout stores a credential, and the bot jobs push through `PUSH_REMOTE`. Search for `checkout credentials` in `lint.yml`, and for `.git/config` and `push token` in `hack/controller-module/bot-pr.sh` and the two bot workflows.
- The release App tokens hold named permissions. Search for `App token` in `references/release-cascade.md`.

### Retired

none

### Removed

- The `workflow_call` trigger of `module-image.yml`. `release.yml` of this repo was its only caller: a code search of the organization finds no other workflow that names the file.

## Slices

### S1: The scan task, its config and its tests

Delivers: An action pinned by a tag is refused; A dangerous trigger is refused; A Dependabot entry with no cooldown is refused; A checkout that stores its credential is refused; An App token with no named permission is refused; An expression in script text is refused; The docs-kit workflow at a release tag is accepted; The cascade gates trigger is accepted; The config holds no other exception; No workflow carries an ignore comment; The downloaded archive matches the pin; The downloaded archive does not match the pin; The scanner on PATH is another version; The required job installs the scanner and runs the scanner tests
Seam: The workflow scan; The scanner install; The workflow and config files
May affect: none
Depends on: none
Done when: `task workflows:scan:test` passes with the pinned scanner on `PATH`, and `task cascade:wiring:check` passes.
Evidence: `evidence/02-fixed-tree/README.md` (outside tool: the config, the fixture trees, the tasks in an included task file and the wiring check on a copy of the tree); `evidence/01-scanner-run/README.md` (outside tool: the findings on today's tree); `evidence/03-library-check-zizmor/sheet.md` (the scanner as a new tool)

### S2: No checkout stores a credential, and the bot jobs push through a push target

Delivers: No checkout stores its credential; A bot job checks out without the App token; A new branch goes to the push target; A bot-only branch is rebuilt through the push target; No push target is set; The push target refuses the push
Seam: The workflow and config files; The bot pull request script
May affect: hack/controller-module/test-bot-pr.sh
Depends on: S1
Done when: `task controller-module:bot-pr:test` and `task workflows:scan:test` pass, and `task workflows:scan` reports no `artipacked` finding on the repository.
Evidence: `evidence/02-fixed-tree/README.md` (outside tool: the push target of the bot script against a scratch origin, and the scanner's own fix of the sixteen checkouts); `evidence/04-outside-facts/README.md` (a fetch with no stored credential)

### S3: Each release App token names its permissions

Delivers: Each App token names exactly its permissions; No App token reaches another repository
Seam: The workflow and config files
May affect: none
Depends on: S1
Done when: `task workflows:scan:test` passes, and `task workflows:scan` reports no `github-app` finding on the repository.
Evidence: `evidence/04-outside-facts/README.md` (the App token action, the permissions of the App, and the library's release-please with two permissions); `evidence/02-fixed-tree/README.md` (outside tool: the scan with the new inputs)

### S4: A controller release starts the module image run by dispatch

Delivers: Module image PR call passes no key; The module image workflow cannot be called; Every key reader runs in the release Environment; Key not yet moved; Image PR created with the release App's token; The release run starts the module image workflow
Seam: The workflow and config files
May affect: none
Depends on: S1
Done when: `task workflows:scan:test` and `task cascade:wiring:check` pass, and `task workflows:scan` reports no `self-repository` finding on the repository.
Evidence: `evidence/04-outside-facts/README.md` (the failed run, the Environment secret, and the GitHub docs on called workflows and on a dispatch of the workflow token); `evidence/02-fixed-tree/README.md` (outside tool: the wiring check on both repairs)

### S5: The fixes that the scan does not see

Delivers: A workflow service image holds a digest; A Dockerfile image holds a digest; The docker entry keeps the Dockerfile images up to date; The devcontainer follows go.mod; A plugin at latest; A plugin with no version; The plugin of the tree is exact
Seam: The workflow and config files; The lint config check
May affect: .github/scripts/lint-config-check-test.sh
Depends on: S1
Done when: `task workflows:scan:test` and `task dev:lint:config:test` pass.
Evidence: `evidence/04-outside-facts/README.md` (the digests of the three images, what the docker ecosystem of Dependabot reads, and the version that `latest` of the plugin means); `evidence/01-scanner-run/README.md` (outside tool: what the default level does not report)

### S6: The repository passes the scan, and CI holds it there

Delivers: No login script holds an expression; The Go module entry has a cooldown; The repository has no finding; The required job scans the repository
Seam: The workflow scan; The workflow and config files
May affect: none
Depends on: S2, S3, S4, S5
Done when: `task workflows:scan` passes on the repository, and `task workflows:scan:test` and `task cascade:wiring:check` pass.
Evidence: `evidence/02-fixed-tree/README.md` (outside tool: the scan reports nothing with every fix, and the wiring check passes with the three steps)
