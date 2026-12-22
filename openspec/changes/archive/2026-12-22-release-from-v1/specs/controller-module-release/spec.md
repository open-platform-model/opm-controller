## MODIFIED Requirements

### Requirement: Module releases are frozen while config differs from the deployed tag
Because the module's generated data follow the `config/` of their branch (`main` or `v1`) on every pull request, module releases SHALL be frozen on a branch while its `config/` differs from the deployed tag's, until the image-bump PR of a controller release carrying that change merges.

#### Scenario: Release frozen while config differs
- **WHEN** `main`'s `config/` differs from the deployed tag's
- **THEN** module releases are frozen until the image-bump PR of a controller release carrying that change merges

### Requirement: The recovery dispatch refuses before any registry login
The recovery dispatch SHALL refuse, before any registry login, unless it runs in `open-platform-model/opm-controller` on `main` or `v1`, `module_tag` matches `^opm_controller-v[0-9]+\.[0-9]+\.[0-9]+$`, the tag exists and is reachable from the branch the dispatch runs on, and exactly one release carries it as a draft.

#### Scenario: Release already published

- **WHEN** the dispatch names a module tag whose release is published
- **THEN** it fails before any module job runs

#### Scenario: Not a module tag, or not main

- **WHEN** the dispatch names `v1.0.0-beta.7`, a module tag not reachable from the dispatched branch, or runs on a branch other than `main` and `v1`
- **THEN** it fails before any module job runs

### Requirement: A controller release opens one pull request on module/controller-image
Once a controller release has been published, the release workflow SHALL start one run of `module-image.yml` for the release tag by a `workflow_dispatch` on the branch that made the release, and SHALL NOT wait for it. That run SHALL open or update one pull request with the release App's token, so its CI runs. The job `module-image-pr` SHALL hold `actions: write` alone, no secret but the workflow token, and one `run:` step.

#### Scenario: Image PR created with the release App's token
- **WHEN** a controller release has been published
- **THEN** the release workflow starts one run of `module-image.yml` for the release tag, and that run opens or updates one pull request on the bot branch of the releasing branch, created with the release App's token so its CI runs

#### Scenario: The release run starts the module image workflow
- **WHEN** `release.yml`'s `module-image-pr` job is read
- **THEN** it needs `release-please` and `publish-release`, it runs only when a release was created, and its permissions are `actions: write` and nothing else
- **AND** it has one step, with no `uses:` key: no checkout and no action
- **AND** that step runs `gh workflow run module-image.yml --ref "${GITHUB_REF_NAME}" -f "tag=${TAG}"`, with `TAG` set from the tag of the release and `GH_TOKEN` set from the workflow token

#### Scenario: A release on v1
- **WHEN** `v1.0.1` is released from `v1`
- **THEN** the pull request goes from `module/controller-image-v1` into `v1`, and `module/controller-image` is not touched

### Requirement: The module image PR sets the deployed controller release and nothing else
The module image PR SHALL set the controller release the module deploys to that release's tag and the manifest-list digest GHCR serves under it, and SHALL change nothing else: no file outside `modules/opm_controller/`, and not the module's generated CRD and RBAC files, which follow the `config/` of the branch.

#### Scenario: Controller release published

- **WHEN** `v1.0.0-beta.6` is published with manifest-list digest `sha256:abc…`
- **THEN** a PR from `module/controller-image` sets the module's image to `ghcr.io/open-platform-model/opm-controller:v1.0.0-beta.6@sha256:abc…`, changes only `modules/opm_controller/controller/controller.cue`, and is titled `fix(deps): deploy controller v1.0.0-beta.6 from the controller module`

#### Scenario: Image PR never releases the controller

- **WHEN** the image PR is merged
- **THEN** release-please proposes a module release and no controller release

### Requirement: The module image run fails when config differs from the controller tag
When the CRDs or RBAC roles under `config/` at the controller release tag differ from those of the branch the run is on, the module image run SHALL fail naming the files and open no PR, because the module release gate would refuse that module.

#### Scenario: Tag behind main

- **WHEN** the dispatch names `v1.0.0-beta.6` and `main` changed a CRD after that tag
- **THEN** the run fails naming the CRD file and opens no PR

### Requirement: The module image run fails for a tag that does not descend from the deployed one
The module image run SHALL also fail and open no PR when the controller release tag does not descend from the controller tag the module deploys, so a re-run or a dispatch never moves the module back, and when the branch the run is on does not hold the tag, so a module never deploys a controller of another branch.

#### Scenario: Older controller tag

- **WHEN** the module deploys `v1.0.0-beta.7` and a re-run or dispatch names `v1.0.0-beta.6`
- **THEN** the run fails and opens no PR

#### Scenario: A tag of another branch

- **WHEN** a dispatch on `main` names a controller tag that only `v1` holds
- **THEN** the run fails and opens no PR

### Requirement: The module/controller-image branch is rebuilt only while it holds bot commits
While a bot branch (`module/controller-image`, or `module/controller-image-v1`) carries only bot commits, a later run SHALL rebuild it from the branch it targets. Once a human commit is on it, the run SHALL add its own commit on top and never rewrite the branch.

#### Scenario: Bot-only image branch is rebuilt
- **WHEN** `module/controller-image` carries only bot commits and the workflow runs again
- **THEN** the run rebuilds the branch from `main`

#### Scenario: Human commit on the image branch
- **WHEN** a human commit is on `module/controller-image` and the workflow runs again
- **THEN** the run adds its own commit on top and does not rewrite the branch

## REMOVED Requirements

### Requirement: The recovery dispatch runs main's scripts against the tag's tree
**Reason**: The recovery dispatch also runs on `v1`, with that branch's scripts.
**Migration**: See "The recovery dispatch runs its branch's scripts against the tag's tree".

## ADDED Requirements

### Requirement: The module image run works on the releasing branch
The run of `module-image.yml` SHALL compare with the branch it is dispatched on and SHALL open its pull request into that branch, from `module/controller-image` on `main` and from `module/controller-image-v1` on `v1`. It SHALL publish nothing on another branch.

#### Scenario: The two branches never share a bot branch
- **WHEN** one controller release runs on `main` and one on `v1`
- **THEN** each opens or updates a pull request of its own, into its own branch

### Requirement: The recovery dispatch runs its branch's scripts against the tag's tree
In a recovery dispatch, the module jobs SHALL check the tag's tree out and run the release scripts (`hack/controller-module/` and `.github/scripts/`) of the branch the dispatch runs on against it, so a script fixed after the tag is the one that runs; the release gate, the opm CLI and the renderer of the install manifest stay the tag's.

#### Scenario: Fixed script runs against the tag
- **WHEN** a script under `hack/controller-module/` or `.github/scripts/` was fixed on the dispatched branch after the module tag
- **THEN** the recovery dispatch runs the fixed script against the tag's tree, with the tag's release gate, opm CLI and renderer of the install manifest

#### Scenario: Renderer stays the tag's
- **WHEN** the render step of the manifest job is read
- **THEN** it runs the renderer from the checked-out tree, and never from the copy of the branch's scripts
