## Purpose

Automate versioning and releases with release-please: Release PRs driven by
Conventional Commits, changelog generation, git tags and GitHub Releases on
merge, and the source-burned version constant bump.

## Requirements

### Requirement: Release PR bumps the annotated version constant
The release-please configuration SHALL list `internal/version/version.go` under the root package's `extra-files`, so every Release PR rewrites the `x-release-please-version`-annotated `Version` constant to the proposed version in the same commit the release tag will point at. The constant SHALL NOT be edited by hand; only the Release PR changes it.

#### Scenario: Release PR includes the constant bump
- **WHEN** release-please opens or updates a Release PR proposing version `X.Y.Z-beta.N` (or `X.Y.Z` once the line reaches GA)
- **THEN** the PR's diff sets `internal/version/version.go`'s `Version` constant to exactly that version

### Requirement: Version bump determination per release line
On the prerelease line (`versioning: prerelease`, `prerelease: true`, current version `X.0.0-beta.N`), every releasable commit, breaking or not, SHALL propose `X.0.0-beta.(N+1)`: the bump never changes the label and never moves the major. On a stable line (after GA, no prerelease suffix), `feat` SHALL propose a MINOR bump, a breaking change a MAJOR bump, and any other releasable commit (`fix`, `perf`, `deps`, `refactor`, `revert`) a PATCH bump. (Requirement: Commits set the proposed version)

#### Scenario: fix commit on the beta line advances the counter
- **WHEN** the current version is `1.0.0-beta.1` and only `fix` commits are releasable
- **THEN** the proposed version SHALL be `1.0.0-beta.2`

#### Scenario: feat commit on the beta line advances the counter
- **WHEN** the current version is `1.0.0-beta.2` and the releasable commits include a `feat`
- **THEN** the proposed version SHALL be `1.0.0-beta.3`, not `1.1.0-beta.1`

#### Scenario: Breaking-change commit on the beta line advances the counter
- **WHEN** the current version is `1.0.0-beta.3` and the releasable commits include a squash commit whose subject (the PR title) is `feat(api)!: ...`
- **THEN** the proposed version SHALL be `1.0.0-beta.4`, never `2.0.0` or `2.0.0-beta.1`

#### Scenario: feat commit on a stable line triggers MINOR bump
- **WHEN** the current version is `1.2.3` and the releasable commits include a `feat`
- **THEN** the proposed version SHALL be `1.3.0`

#### Scenario: fix-only commits on a stable line trigger PATCH bump
- **WHEN** the current version is `1.2.3` and the releasable commits include `fix` or `perf` but no `feat`
- **THEN** the proposed version SHALL be `1.2.4`

#### Scenario: Breaking-change commit on a stable line triggers MAJOR bump
- **WHEN** the current version is `1.2.3` and the releasable commits include a squash commit whose subject (the PR title) carries `!`, such as `feat!:` or `fix(deps)!:`
- **THEN** the proposed version SHALL be `2.0.0`

### Requirement: Beta prerelease line
The release-please package `"."` SHALL be configured with `versioning: prerelease`, `prerelease: true` and `prerelease-type: beta` while the controller is on its beta line. From its first beta, a prerelease line (opmodel.dev/core@v2, library, cli, opm-controller) is on the path to GA. Every beta GitHub Release SHALL be flagged Pre-release. GA drops the suffix: `prerelease: false` plus a visible carrier commit per package, in dependency order.

#### Scenario: Beta releases are flagged Pre-release
- **WHEN** the Release PR for `1.0.0-beta.N` is merged
- **THEN** release-please creates tag `v1.0.0-beta.N` and a GitHub Release marked Pre-release, and the image and the example assets are published under that tag

#### Scenario: Breaking change during beta carries its migration note
- **WHEN** a pull request titled `feat(api)!: ...`, whose body describes the migration, is squash-merged on the beta line
- **THEN** the next Release PR proposes the next `-beta.N`, its CHANGELOG section lists the PR title as a breaking-change entry linking the pull request, and the migration note is read from that pull request

#### Scenario: Controller break waits for a cli that can drive it
- **WHEN** a controller `feat!` changes behavior the newest released cli cannot drive
- **THEN** it merges only after a cli release that can drive it, ships as the next `1.0.0-beta.N`, and no `release-as` value moves the controller to `1.1.0-beta.1` or any other minor or major

#### Scenario: Label flip alone keeps the old label
- **WHEN** only `prerelease-type` changes from `alpha` to `beta` while the manifest reads `1.0.0-alpha.22` and `release-please-config.json` carries no `release-as`
- **THEN** the next Release PR proposes `1.0.0-alpha.23`, which is why the crossing sets `"release-as": "1.0.0-beta.1"` in `release-please-config.json`

#### Scenario: GA drops the suffix
- **WHEN** the config sets `prerelease: false` and a visible carrier commit lands on `main` while the manifest reads `1.0.0-beta.N`
- **THEN** the Release PR proposes `1.0.0` and the GitHub Release is not marked Pre-release

### Requirement: Release runs serialized
The release workflow SHALL declare a workflow-level concurrency group keyed by the pushed ref with `cancel-in-progress: false`, so at most one release run executes at a time. Before any asset upload or publication, the workflow SHALL confirm that exactly one GitHub Release carries the release tag, and SHALL fail without uploading or publishing otherwise.

#### Scenario: Two pushes in quick succession
- **WHEN** the Release PR for `v1.0.0-beta.3` merges and another commit lands on `main` seconds later
- **THEN** the second run waits for the first to finish, and exactly one draft release exists for `v1.0.0-beta.3`

#### Scenario: Duplicate release for a tag
- **WHEN** two releases carry the tag `v1.0.0-beta.3`
- **THEN** every upload step and the publish job fail with a message naming the count, and neither release is published

### Requirement: Release assets upload only to a draft release
Every step that uploads an asset to the GitHub Release (`install.yaml` of a module release, `opm-examples.tar.gz`, the example manifests) SHALL first confirm that the single release for the tag is a draft and SHALL fail without uploading when it is published. Replacing an existing asset (`--clobber`) SHALL be used only on a draft. Every GitHub CLI call in the release workflow SHALL name the repository explicitly. Source: enhancement 0021 ("Release tags are immutable").

#### Scenario: Upload to the draft
- **WHEN** the example publishing job uploads `opm-examples.tar.gz` for a release that is still a draft
- **THEN** the upload succeeds, and re-running the job replaces the asset on the draft

#### Scenario: Module manifest upload to the draft
- **WHEN** the module publish job uploads `install.yaml` for `opm_controller-v0.2.0` while its release is a draft
- **THEN** the upload succeeds, and re-running the job replaces the asset on the draft

#### Scenario: Upload to a published release refused
- **WHEN** an upload step runs for a tag whose release is already published
- **THEN** the step fails before uploading and tells the operator to release the next version instead

### Requirement: Release published once after every release job
The release workflow SHALL contain a publish job (`publish-release`) that depends on every job producing a release artifact (the image job and the example publishing job), runs only when the controller package `"."` created a release (a module-only release does not run it), holds `contents: write` and no other write permission, checks out only the files it runs, confirms the required asset `opm-examples.tar.gz` is attached to the draft, and then publishes the draft.

#### Scenario: All release jobs succeed
- **WHEN** the image and example jobs finish successfully for `v1.0.0-beta.3`
- **THEN** `publish-release` publishes the draft, and the GitHub Release is public, flagged Pre-release and carries every asset

#### Scenario: A release job fails
- **WHEN** the example publishing job fails for `v1.0.0-beta.3`
- **THEN** `publish-release` does not run, the release stays a draft, and "Re-run failed jobs" on the same workflow run completes and publishes it

#### Scenario: Required asset missing
- **WHEN** `publish-release` runs and the draft lacks `opm-examples.tar.gz`
- **THEN** the job fails and the release stays a draft

#### Scenario: Module-only release
- **WHEN** a push to `main` creates only a module release
- **THEN** `publish-release` does not run

#### Scenario: No controller manifest
- **WHEN** a controller release `v1.0.0-beta.9` is published
- **THEN** its GitHub Release carries `opm-examples.tar.gz` and no `install.yaml`

### Requirement: Release tags are never moved, deleted or re-created
No workflow, task or script in this repository SHALL move, delete or re-create a git tag or delete a GitHub Release. A failed run before publish SHALL be recovered by re-running its failed jobs; a wrong published release SHALL be fixed by releasing the next version. Source: enhancement 0021 ("Release tags are immutable").

#### Scenario: Workflows carry no tag mutation
- **WHEN** `.github/workflows/`, `.github/scripts/`, `Taskfile.yml`, `.tasks/` and `hack/` are searched for `git tag`, a `git push` of a tag ref (`refs/tags/`, `--tags`, `--mirror`, a delete or force refspec), `gh release delete`, `gh release edit --tag`/`--target`, or a write to the git refs API
- **THEN** no match exists

#### Scenario: Broken published release
- **WHEN** a published release turns out to ship a broken image or asset
- **THEN** a `fix` commit cuts the next `1.0.0-beta.N`, and the broken release and its tag stay as they are

### Requirement: The opm CLI version is pinned in one file
The opm CLI release that CI and the release workflow install SHALL be declared once, in a repo-root file `.opm-cli-version` holding exactly one line: the cli tag (for example `v1.0.0-beta.4`). Every workflow step that installs the opm CLI SHALL read the version from that file and SHALL fail before installing when the file is missing or its content is not a `v`-prefixed SemVer tag. No workflow file SHALL carry an opm CLI version literal.

#### Scenario: Every install reads the file
- **WHEN** the workflows under `.github/workflows/` are searched for `cli/cmd/opm@v`
- **THEN** there is no match, and each `go install` of `github.com/open-platform-model/cli/cmd/opm` takes its version from `.opm-cli-version`

#### Scenario: Malformed pin fails fast
- **WHEN** `.opm-cli-version` contains `latest` or is empty
- **THEN** the install step fails with a message naming `.opm-cli-version`, before any `go install` runs

#### Scenario: Release job installs the pin of the release tag
- **WHEN** the release workflow publishes example modules for tag `vX`
- **THEN** it installs the opm CLI version recorded in `.opm-cli-version` at tag `vX`

### Requirement: Forced version via the release-as config key
A forced version SHALL be a `release-as` value on package `"."` of `release-please-config.json`, set by a normal pull request and removed by the next pull request once the GitHub Release for that version is cut. GA needs no forced version: `prerelease: false` plus a visible carrier commit is enough. A `release-as` value sets the proposed version but does not by itself open a Release PR; one opens only once a commit of a visible type has landed since the last release.

#### Scenario: Forced version set by a normal PR
- **WHEN** a pull request that sets `"release-as": "1.0.0-beta.1"` on package `"."` merges while the manifest reads `1.0.0-alpha.22`, and a commit of a visible type has landed since the last release
- **THEN** the Release PR proposes `1.0.0-beta.1` regardless of the commit types since the last release

#### Scenario: The next PR removes the value once the release is cut
- **WHEN** the GitHub Release `v1.0.0-beta.1` has been cut while `release-please-config.json` still sets `"release-as": "1.0.0-beta.1"`
- **THEN** the next pull request removes the key, and after it merges the next releasable commit proposes `1.0.0-beta.2` per "Version bump determination per release line"

#### Scenario: Config carries release-as only while a forced release is pending
- **WHEN** `release-please-config.json` is inspected on `main` and the version its `release-as` would force is already a release tag and the pull request after that release's cut has merged, or no forced version is pending
- **THEN** it SHALL contain no `release-as` key at the root or in any package

#### Scenario: A footer forces nothing
- **WHEN** a pull request whose body or branch commits carry `Release-As: 1.1.0-beta.1` is squash-merged under the Merge settings of workspace RELEASING.md "Owner settings", and `release-please-config.json` carries no `release-as`
- **THEN** the squash commit on `main` is the PR title alone, and the next Release PR proposes the automated bump, not `1.1.0-beta.1`

#### Scenario: A hidden-type carrier waits for a visible commit
- **WHEN** the only commit since the last release is the `ci:` pull request that set `release-as`
- **THEN** release-please opens no Release PR; the forced version is proposed once a commit of a visible type lands

### Requirement: Dependabot leaves cuelang.org/go to library releases
The `gomod` entry of `.github/dependabot.yml` SHALL ignore the dependencies `cuelang.org/go` and `cuelabs.dev/go/oci/ociregistry` (the CUE team's OCI module, whose version the library's `go.mod` sets, `cuelang.org/go` setting only a floor), so the controller's CUE version moves only through a library release.
Other third-party Go modules SHALL keep their Dependabot updates.
(Requirement: The controller's CUE version moves only through a library release)
**Source**: owner decision j4 of the kernel beta.1 plan walkthrough (2026-10-03); workspace RELEASING.md, section "Pin classes".

#### Scenario: New CUE release opens no Dependabot PR
- **WHEN** a new `cuelang.org/go` version is published and Dependabot's weekly `gomod` run executes
- **THEN** Dependabot opens no pull request for `cuelang.org/go` or `cuelabs.dev/go/oci/ociregistry` in opm-controller

#### Scenario: CUE arrives with a library release
- **WHEN** a library release that requires a newer `cuelang.org/go` is pinned by the cascade's library bump
- **THEN** that bump pull request moves `cuelang.org/go` in `go.mod` and `go.sum` to at least the version the library requires, and the cascade reports the move as a warning (`.tasks/cascade/cascade.sh`, Phase C, `warn_deps`)

#### Scenario: Other third-party modules still update
- **WHEN** a newer `github.com/fluxcd/pkg/runtime` is published
- **THEN** Dependabot still proposes the bump

### Requirement: The changelog groups entries under the visible sections
The workflow SHALL generate and maintain a `CHANGELOG.md` file at the repository root for the controller package. Entries SHALL be grouped under the visible sections that `release-please-config.json` declares (Features, Bug Fixes, Performance Improvements, Reverts, Dependencies, Code Refactoring). Commits of a hidden type (`docs`, `chore`, `test`, `ci`, `build`) SHALL NOT appear.

#### Scenario: Changelog includes all commit types
- **WHEN** the Release PR is created or updated
- **THEN** `CHANGELOG.md` SHALL list every commit since the last release whose type has a visible section in `release-please-config.json` and that changes a file outside `modules/opm_controller/`, grouped under that section, with commit messages as entries, and SHALL list no commit of a hidden type

### Requirement: Earlier changelog entries stay as they are
Documentation entries already in CHANGELOG.md from earlier releases SHALL stay as they are.

#### Scenario: Changelog preserves history
- **WHEN** a new release is cut
- **THEN** the new changelog section SHALL be prepended to existing content, preserving prior release entries

### Requirement: A module-only commit stays out of the root changelog
A commit that changes only files under the controller module's directory `modules/opm_controller/` belongs to the module's own changelog (see `controller-module-release`) and SHALL NOT appear in the root `CHANGELOG.md`.

#### Scenario: Module-only commit stays out of the controller changelog
- **WHEN** `fix(deps): deploy controller v1.0.0-beta.6 from the controller module`, which changes only `modules/opm_controller/`, is merged
- **THEN** the controller's Release PR and root `CHANGELOG.md` do not list it

### Requirement: A merged Release PR creates the tag and a draft GitHub Release
When a Release PR is merged to `main`, release-please SHALL create the git tag eagerly at the release commit and a GitHub Release in draft state with the changelog section as release notes. The controller package `"."` tags `vX.Y.Z` (e.g. `v0.2.0`, or `v1.0.0-beta.6` on the beta line); the controller module's package tags `opm_controller-vX.Y.Z` (see `controller-module-release`).

#### Scenario: Release PR merged
- **WHEN** the Release PR is merged to `main`
- **THEN** release-please creates a git tag matching the version (prefixed with `v` for the controller, with `opm_controller-v` for the module) at the release commit and a draft GitHub Release with the changelog for that version as the body, and the release is not visible as published until every release job has succeeded

#### Scenario: Release PR closed without merge
- **WHEN** the Release PR is closed without merging
- **THEN** no tag or release SHALL be created; the next push to `main` re-opens or creates a new Release PR

### Requirement: Releases are drafts that a publish job makes public
Each release-please package SHALL be configured with `draft: true` and `force-tag-creation: true`. A controller release's draft SHALL become public only through the publish job `publish-release` defined in "Release published once after every release job"; a module release's draft only through the module's final publish job `module-publish-release`.

#### Scenario: Config enables draft-first
- **WHEN** `release-please-config.json` is inspected on `main`
- **THEN** package `"."` and package `"modules/opm_controller"` SHALL each set `"draft": true` and `"force-tag-creation": true`

### Requirement: Commits set the proposed version
The workflow SHALL determine the proposed version from the commits since the last release tag using Conventional Commits v1 semantics, applied per release line. (Requirement: Version bump determination per release line)
A breaking change is a `!` after the type or scope in the commit subject, which for a squash-merged PR is the PR title, the only text the squash commit carries (`squash_merge_commit_message: BLANK`).
A `docs` commit is not releasable and proposes no bump.

#### Scenario: A breaking change is a ! in the PR title
- **WHEN** a pull request is squash-merged and its title has a `!` after the type or scope
- **THEN** it is a breaking change, and the PR title is the only text the squash commit carries

#### Scenario: A docs commit proposes no bump
- **WHEN** the only commit since the last release tag is a `docs` commit
- **THEN** it is not releasable and proposes no bump

### Requirement: The release-please workflow opens or updates a Release PR on every push to main
The release-please workflow SHALL run on every push to the `main` branch. It SHALL open a Release PR if releasable commits exist since the last release tag. Releasable commits are those whose type has a visible changelog section in `release-please-config.json` (`feat`, `fix`, `perf`, `revert`, `deps`, `refactor`). If a Release PR already exists, it SHALL update the PR with the latest accumulated changes.

#### Scenario: First feat commit after a release
- **WHEN** a `feat(scope): description` commit is pushed to `main` and no open Release PR exists
- **THEN** release-please opens a new Release PR proposing the next version per "Version bump determination per release line", with an updated CHANGELOG.md

#### Scenario: Subsequent fix commit with open Release PR
- **WHEN** a `fix(scope): description` commit is pushed to `main` and a Release PR already exists
- **THEN** release-please updates the existing Release PR to include the new fix in the changelog, adjusting the proposed version if needed

#### Scenario: Refactor commits still cut a release
- **WHEN** only `refactor` commits are pushed since the last release
- **THEN** release-please opens a Release PR listing them under Code Refactoring

### Requirement: Hidden commit types do not open a Release PR
As in requirement "The release-please workflow opens or updates a Release PR on every push to main": `docs`, `chore`, `test`, `ci` and `build` are hidden and SHALL NOT by themselves open a Release PR, and a `release-as` value in `release-please-config.json` does not make them releasable. Hiding `docs` keeps a doc-only commit from cutting a controller release that would cascade a pointless bump into the cli (owner decision 2026-10-01 (RELEASING.md, Pin classes)).

#### Scenario: Only non-releasable commits
- **WHEN** only `docs`, `chore`, `test`, `ci` or `build` commits are pushed since the last release, whether or not `release-please-config.json` carries a `release-as` value
- **THEN** release-please SHALL NOT open a Release PR (no version bump warranted)

#### Scenario: Docs-only commits do not cut a release
- **WHEN** only `docs` commits are pushed since the last release
- **THEN** release-please SHALL NOT open a Release PR, and `release-please-config.json` SHALL declare the `docs` section with `"hidden": true`

### Requirement: The release-pin gate is a step of an existing job
On every Release PR, the release-pin gate (G1, workspace RELEASING.md, section "Gates") SHALL run as a step inside an existing CI job that runs on every pull request, never as a job of its own, so a skipped job can never report a pass. The same check SHALL be runnable locally as one task. The job carrying the gate SHALL report a check name no other workflow job in the repo uses (`Lint`), so a ruleset can require exactly that check.

#### Scenario: The gate's check name is unique
- **WHEN** the `name:` of every job under `.github/workflows/` is listed
- **THEN** the job carrying the release-pin gate reports `Lint`, and no other job reports that name

### Requirement: A Release PR is told by its head branch
As in requirement "The release-pin gate is a step of an existing job": A PR is a Release PR when `${{ github.head_ref || github.ref_name }}` starts with `release-please--`, except the controller module's release PR (`release-please--branches--<main or v1>--components--opm_controller`): the module release gate (`controller-module-release`) checks its pins. On pull requests that are not Release PRs the gate step SHALL be skipped.

#### Scenario: Ordinary PRs skip the gate
- **WHEN** a pull request's head branch does not start with `release-please--`
- **THEN** the gate step is skipped and the job's result depends only on its other steps

#### Scenario: The module's release PR skips the gate
- **WHEN** the head branch is `release-please--branches--main--components--opm_controller` or `release-please--branches--v1--components--opm_controller`
- **THEN** the release-pin gate step is skipped and the module release gate step runs

### Requirement: The gate fails on a replace directive or an unreleased pin
As in requirement "The release-pin gate is a step of an existing job": The gate SHALL fail the job when any of the following holds on the PR head:
- `go.mod` carries a `replace` directive;
- a required module under `github.com/open-platform-model/` is pinned to a Go pseudo-version, or to a version that is not an existing tag of that module's repository;
Each failure SHALL name the offending file and pin.
(Requirement: The gate fails on a dev pin or a tracked local-module file)

#### Scenario: Replace directive blocks the release
- **WHEN** a Release PR head has `replace github.com/open-platform-model/library => ../library` in `go.mod`
- **THEN** the gate step fails and its output names the replace directive

#### Scenario: Pseudo-version blocks the release
- **WHEN** a Release PR head pins `github.com/open-platform-model/library v1.0.0-beta.2.0.20261001120000-abcdef123456`
- **THEN** the gate step fails and names the module and version

#### Scenario: Untagged version blocks the release
- **WHEN** a Release PR head pins `github.com/open-platform-model/library v1.0.0-beta.9` and the library repository has no tag `v1.0.0-beta.9`
- **THEN** the gate step fails and names the module and version

### Requirement: The gate fails on a dev pin or a tracked local-module file
As in requirement "The release-pin gate is a step of an existing job": The gate SHALL fail the job when any of the following holds on the PR head:
- a published fixture's `cue.mod/module.cue` (`test/fixtures/modules/*`, `test/fixtures/modulepackages/*`) pins a dependency version containing `-0.dev.`;
- any `cue.mod/local-module.cue` is tracked by git.
Each failure SHALL name the offending file and pin.
(Requirement: The gate fails on a replace directive or an unreleased pin)

#### Scenario: Dev CUE pin in a published fixture blocks the release
- **WHEN** a Release PR head has `test/fixtures/modules/hello/cue.mod/module.cue` pinning `v: "v2.0.0-0.dev.20261001"`
- **THEN** the gate step fails and names the file

#### Scenario: Tracked local-module.cue blocks the release
- **WHEN** a Release PR head tracks `test/fixtures/modules/hello/cue.mod/local-module.cue`
- **THEN** the gate step fails and names the file

#### Scenario: Clean release PR passes
- **WHEN** a Release PR head has no replace directive, pins `github.com/open-platform-model/library` to an existing tag, and no published fixture carries a dev pin or a tracked `local-module.cue`
- **THEN** the gate step passes

### Requirement: Dependabot ignores the OPM Go modules
The `gomod` entry of `.github/dependabot.yml` SHALL ignore every dependency matching `github.com/open-platform-model/*`. Those pins move only through the release cascade, which titles a shipped bump `fix(deps)` so it releases (workspace RELEASING.md, section "Pin classes").

#### Scenario: Library release opens no Dependabot PR
- **WHEN** library publishes a new tag
- **THEN** Dependabot opens no PR bumping `github.com/open-platform-model/library` in opm-controller

### Requirement: Dependabot ignores the cascade references of the .github repository
As in requirement "Dependabot ignores the OPM Go modules": The `github-actions` entry SHALL ignore `open-platform-model/.github*`: the cascade references move together, one `.github` SHA for the repo, only through a `ci(deps): pin the cascade to .github <sha7>` pull request (Phase 3 wiring contract (version 3.1) §2.4, §10.1 item 7).

#### Scenario: A .github main commit opens no Dependabot PR
- **WHEN** a commit lands on `open-platform-model/.github` `main` after the repo's pinned SHA
- **THEN** Dependabot opens no PR moving any `open-platform-model/.github` reference, and the five references keep one SHA

### Requirement: Third-party updates continue under Dependabot
Third-party Go modules, except `cuelang.org/go` and `cuelabs.dev/go/oci/ociregistry` (see "Dependabot leaves cuelang.org/go to library releases"), and other GitHub Actions SHALL keep their Dependabot updates. (Requirement: Dependabot ignores the OPM Go modules) (Requirement: Dependabot ignores the cascade references of the .github repository)

#### Scenario: Third-party bumps continue
- **WHEN** a new `k8s.io/api` release exists
- **THEN** Dependabot still proposes the grouped Kubernetes bump

### Requirement: Moving the opm CLI pin cuts no release
As in requirement "The opm CLI version is pinned in one file": The pin is a release-tool pin: moving it SHALL be a `ci(deps)` commit and SHALL cut no release (workspace RELEASING.md, section "Pin classes").

#### Scenario: Moving the pin is a ci(deps) commit
- **WHEN** the opm CLI pin in `.opm-cli-version` is moved
- **THEN** moving it is a `ci(deps)` commit and cuts no release

### Requirement: A release-as value left in place re-proposes its version
A forced version SHALL be a `release-as` value on package `"."` of `release-please-config.json`, set by a normal pull request and removed by the next pull request once the GitHub Release for that version is cut. While the value stays, release-please proposes exactly that version on every Release PR, so a value left in place after its release re-proposes an already-published version.

#### Scenario: A value left in place re-proposes its version
- **WHEN** the `release-as` value stays after the GitHub Release for that version is cut
- **THEN** release-please proposes exactly that version on every Release PR, so it re-proposes an already-published version

### Requirement: The release-as key crosses a boundary the automated bump cannot reach
A forced version SHALL be a `release-as` value on package `"."` of `release-please-config.json`, set by a normal pull request and removed by the next pull request once the GitHub Release for that version is cut. The key is the required mechanism to cross a boundary the automated bump cannot reach (changing the prerelease label of a suffixed version, for example alpha to beta) and MAY pin an exact version at any crossing.

#### Scenario: The key crosses a boundary the automated bump cannot reach
- **WHEN** the prerelease label of a suffixed version must change, for example alpha to beta
- **THEN** the `release-as` key is the required mechanism to cross that boundary and MAY pin an exact version at any crossing

### Requirement: A Release-As commit footer is not relied on
As in requirement "Forced version via the release-as config key": A `Release-As:` commit footer SHALL NOT be relied on: the squash commit on `main` carries only the PR title (`squash_merge_commit_message: BLANK`, workspace RELEASING.md, section "Owner settings"), so a footer in the PR body or a branch commit never reaches `main`.

#### Scenario: A footer in the PR body never reaches main
- **WHEN** a pull request body or a branch commit carries a `Release-As:` footer and the pull request is squash-merged
- **THEN** the squash commit on `main` carries only the PR title (`squash_merge_commit_message: BLANK`), so the footer never reaches `main`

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

### Requirement: The cascade action dispatches upstream-released only to the cli
As in requirement "The notify-downstream job has exactly one step, the cascade action": The action mints the App token and SHALL dispatch `upstream-released` only to `cli` (Phase 3 wiring contract (version 3.1) §3.1, §4.3, §4.6, §10.1 item 9; workspace RELEASING.md, "Notify after publish").

#### Scenario: Published release notifies the cli
- **WHEN** the release run for `v1.0.0-beta.9` publishes the draft with `opm-examples.tar.gz` attached
- **THEN** `notify-downstream` runs after `publish-release` in the `cascade` Environment, and the cli receives a `repository_dispatch` of type `upstream-released` with source `opm-controller` and tag `v1.0.0-beta.9`

### Requirement: The cascade App key is read only by the notify job
As in requirement "The notify-downstream job has exactly one step, the cascade action": The key SHALL be read only in the caller-owned `notify-downstream` or `publish` job, which declares `environment: cascade` and passes `secrets.CASCADE_APP_PRIVATE_KEY` only as the `private-key` input of the SHA-pinned cascade action; that job SHALL have no checkout or `run:` of its own, and no `env:`, `container:` or `services:`; no reusable call SHALL pass `secrets:` or `secrets: inherit`.

#### Scenario: The private key is read only by the notify job
- **WHEN** the key `CASCADE_APP_PRIVATE_KEY` is read
- **THEN** it is read only in the caller-owned `notify-downstream` or `publish` job, as the `private-key` input of the SHA-pinned cascade action

### Requirement: The controller's CUE version moves only through a library release
As in requirement "Dependabot leaves cuelang.org/go to library releases": the library bumps CUE in its own pull request, where the closedness canary runs, and the controller picks the new version up when the release cascade (or a hand-made `fix(deps)` pull request) moves the library pin, whose `go get` of the library raises `cuelang.org/go` by minimal version selection (kept by `go mod tidy`). Other third-party Go modules SHALL keep their Dependabot updates.
**Source**: owner decision j4 of the kernel beta.1 plan walkthrough (2026-10-03); workspace RELEASING.md, section "Pin classes".

#### Scenario: The controller picks up CUE with the library pin
- **WHEN** the release cascade or a hand-made `fix(deps)` pull request moves the library pin
- **THEN** the controller picks the new CUE version up, because the `go get` of the library raises `cuelang.org/go` by minimal version selection

### Requirement: The publish job leaves the Pre-release flag unchanged and succeeds on a published release
As in requirement "Release published once after every release job" (a publish job (`publish-release`)): It SHALL leave the Pre-release flag set by release-please unchanged. When the release is already published it SHALL succeed without changing anything.

#### Scenario: The Pre-release flag stays as release-please set it
- **WHEN** `publish-release` publishes a draft
- **THEN** the Pre-release flag set by release-please is unchanged

#### Scenario: A published release is left as it is
- **WHEN** the release is already published
- **THEN** `publish-release` succeeds without changing anything

### Requirement: Only the cascade notify job and the module's image-bump PR job depend on the publish job
As in requirement "Release published once after every release job" (a publish job (`publish-release`)): The only jobs that SHALL depend on it are the cascade notify job and the module's image-bump PR job (`module-image-pr`, see `controller-module-release`), neither of which produces a release artifact.

#### Scenario: Only two jobs depend on the publish job
- **WHEN** the jobs that depend on `publish-release` are listed
- **THEN** they are the cascade notify job and the module's image-bump PR job (`module-image-pr`, see `controller-module-release`)

### Requirement: A breaking change during beta is a ! in the PR title and advances the beta counter
As in requirement "Beta prerelease line": A breaking change is still allowed during beta, but only as a `!` in the PR title (`feat!:`), which becomes the CHANGELOG entry; its migration note goes in the PR body, which the entry links and which never reaches `main`. It SHALL advance the `-beta.N` counter and never move the module path to a new major.

#### Scenario: A breaking change during beta is a ! in the PR title
- **WHEN** a breaking change is made during beta
- **THEN** it is allowed only as a `!` in the PR title (`feat!:`), which becomes the CHANGELOG entry

#### Scenario: A breaking change advances the beta counter
- **WHEN** a breaking change is made during beta
- **THEN** it advances the `-beta.N` counter and never moves the module path to a new major

### Requirement: Stable lines keep the normal SemVer rule and the controller module follows its 0.x rule
As in requirement "Beta prerelease line": Stable lines (opmodel.dev/catalogs/opm@v4 and the module fleets) keep the normal SemVer rule: a break is a new major. The controller module's own package SHALL follow its 0.x rule instead (`controller-module-release`).

#### Scenario: A break on a stable line is a new major
- **WHEN** a break lands on a stable line (`opmodel.dev/catalogs/opm@v4` or a module fleet)
- **THEN** it is a new major

#### Scenario: The controller module's package follows its 0.x rule
- **WHEN** the controller module's own package is released
- **THEN** it follows its 0.x rule instead (`controller-module-release`)

### Requirement: Beta breaks wait for owner sign-off or for the cli that can drive them
As in requirement "Beta prerelease line": A core beta break that would force a catalogs/opm major needs owner sign-off. A controller `feat!` that the released cli cannot drive SHALL merge only after the cli release that can drive it, and no `release-as` value SHALL hop the controller to a new minor or major (such as `1.1.0-beta.1`) during beta.

#### Scenario: A core beta break that forces a catalogs/opm major needs owner sign-off
- **WHEN** a core beta break would force a catalogs/opm major
- **THEN** it needs owner sign-off

### Requirement: A label change of a version that carries a suffix needs a release-as value
As in requirement "Beta prerelease line": Changing `prerelease-type` alone SHALL NOT be relied on to change the label of a version that already carries a suffix; a label change needs a `release-as` value (see "Forced version via the release-as config key").

#### Scenario: A label change needs a release-as value
- **WHEN** the label of a version that already carries a suffix must change
- **THEN** it needs a `release-as` value

### Requirement: The release config rewrites no site page
The `extra-files` of the root package in `release-please-config.json` SHALL NOT hold a page under `docs/site/`. A site page names a version through a docs-kit placeholder, which no release tool rewrites.

#### Scenario: The release config names no site page
- **WHEN** `release-please-config.json` is read
- **THEN** the `extra-files` of the package `"."` hold `internal/version/version.go` and no path under `docs/site/`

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

### Requirement: The notify-downstream job sends a controller tag
The `tag` input SHALL be the controller tag that the run released, else the tag of the controller release that the released module deploys. The cascade action refuses a module tag.

#### Scenario: A module release sends a controller tag
- **WHEN** a run releases only the module `opm_controller-v1.0.3`, which deploys the controller `v1.0.3`
- **THEN** the action gets the tag `v1.0.3`
