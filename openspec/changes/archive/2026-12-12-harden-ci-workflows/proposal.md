# Proposal

## Why

The controller releases 1.0.0 soon, and its CI workflows still hold findings that a workflow scanner reports. A real run of the scanner on `main` reports 29: sixteen checkouts store their token in the git config, four release App tokens hold every permission of the App, two login steps hold a token in script text, Dependabot moves a Go module with no waiting time, the docs-kit workflow is pinned by a tag with no recorded exception, and more. No check runs a scanner today, so a fixed finding can come back unseen. The owner decided that every scanner finding is fixed before 1.0.0 and that the scanner runs on every pull request (tracker: open-platform-model/.github issue 38).

One job is also broken. When a controller release calls `module-image.yml` as a reusable workflow, the job that opens the module image pull request gets an empty release App key and fails (the release run of 2026-10-23). The same workflow passes when it is started by dispatch. The spec of this repo says that a called job reads the key of its Environment by itself. GitHub does not work that way: the caller must pass the secret, and the wiring check of this repo refuses a caller that names the key.

## What Changes

- The workflow scanner zizmor, at one exact version, scans the workflows and the Dependabot config through a new task, `task workflows:scan`. It runs offline. Any finding fails it.
- The required `Lint` job installs the scanner, checks the download against a sha256 that this repo commits, runs the tests of the scanner config and scans the repository.
- One config file, `.github/zizmor.yml`, holds every exception with its reason. There are two: the docs-kit workflow may be pinned by release tag, and the cascade gates workflow may run on `pull_request_target`.
- Every checkout sets `persist-credentials: false`. The two bot jobs (`module-image.yml`, `module-deps.yml`) no longer check out with the release App token: `bot-pr.sh` gets a push target of its own, `PUSH_REMOTE`, and only the step that runs it holds the token.
- Every release App token names the permissions that its job uses. No token holds the issues permission any more.
- The release run starts `module-image.yml` by dispatch, with the workflow token of a job whose only grant is `actions: write`. `module-image.yml` can no longer be called as a reusable workflow. The release run does not wait for the run that it started.
- The two login steps that run `docker login` in a script get the token, the user and the registry from the environment.
- The images of the workflow services and of the `Dockerfile` are named by tag and digest. Dependabot gets a `docker` entry for the `Dockerfile`, and its `gomod` entry waits seven days, as its entry for actions does.
- The plugin of the custom linter build is pinned at an exact version, and the lint config check refuses a plugin version that is not exact.
- The devcontainer image names the Go version of `go.mod`.
- Not in this change: the `--privileged` flag of the devcontainer, which the road to 1.0.0 places after the stable release. The Task version needs no change here: every workflow installs the exact version 3.54.0.

## User stories

- As the owner, I want a pull request that adds an unsafe workflow form to fail a required check, so that a fixed finding cannot come back unseen.
- As the owner, I want a controller release to open the module image pull request without a dispatch by hand, so that the controller module follows each release.
- As a reviewer, I want every scanner exception in one file with its reason, so that I can see what the repo accepts and why.
- As a contributor, I want one task that runs the same scan as CI, so that I see a finding before I push.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `workflow-hardening`: nine added requirements (the scanner in the required job, the scanner pin, the scanner exceptions, checkouts with no stored credential, the permissions of the release App tokens, the registry login steps, images by digest, the Dependabot entries, the devcontainer image) and two changed ones (the jobs that read the release App key, and the rule on reusable calls and the key).
- `controller-module-release`: one changed requirement. A controller release starts the module image workflow by dispatch.
- `lint-config-check`: one added requirement. Every plugin of the linter build names an exact version.

## Impact

**SemVer: no release.** No API type, no reconciler and no file of the controller module changes. The commits of the build have the type `ci` or `build`, which release nothing in this repo. The `Dockerfile` names the same two base images as today, now with their digest, so the next release image is built on the base that the tags name today. After GA the class would be the same: no release.

**Files:** `.tasks/workflows.yaml` (new), `Taskfile.yml` (one include), `.github/zizmor.yml` (new), `.tasks/workflows-scan-test.sh` with its fixture trees (new), ten of the fourteen workflows under `.github/workflows/` (not `cascade-gates.yml`, `cite-lint.yml`, `deps-cascade.yml` and `docs.yml`), `.github/dependabot.yml`, `hack/controller-module/bot-pr.sh` and its test, `.github/scripts/lint-config-check.sh` and its test, `.custom-gcl.yml`, `Dockerfile`, `.devcontainer/devcontainer.json`, `AGENTS.md` and three files under `references/`.

**New tool:** zizmor 1.33.1 runs in CI. A machine that runs `task workflows:scan` needs that version on `PATH`. The install task covers linux amd64.

**Complexity (Principle VII):** the change adds one tool, one task file and about forty shell test cases. The tool is the check that the owner asked for. The tests show that each rule still refuses and each exception still holds after a version bump of the tool, and they hold the fixes that the scanner cannot see.

**Open pull requests:** five Dependabot pull requests touch workflow files (334, 341, 342, 345, 346). Each changes only the `uses:` line of an action. Pull request 341 moves the App token action in the four steps that this change gives new inputs; the changed lines do not touch, so either order merges. The release pull request 339 touches no workflow. This change does not merge, close or edit any of them. The active changes `add-registry-auth` and `add-cross-namespace-source-grants` touch nothing under `.github/`.

**Risk:** no test can start a workflow on GitHub. The dispatch from the release run, the App tokens with fewer permissions and the push of a bot job with the token in the address are first shown by the next controller release. The design says what is known and how to recover.

## Enhancement

None.
