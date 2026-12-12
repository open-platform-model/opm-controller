# Spec Delta

## MODIFIED Requirements

### Requirement: A controller release opens one pull request on module/controller-image
Once a controller release has been published, the release workflow SHALL start one run of `module-image.yml` for the release tag by a `workflow_dispatch` on `main`, and SHALL NOT wait for it. That run SHALL open or update one pull request on the branch `module/controller-image`, created with the release App's token so its CI runs. The job that starts the run (`module-image-pr`) SHALL hold the grant `actions: write` alone, no secret but the workflow token, and one `run:` step.

#### Scenario: Image PR created with the release App's token
- **WHEN** a controller release has been published
- **THEN** the release workflow starts one run of `module-image.yml` for the release tag, and that run opens or updates one pull request on `module/controller-image`, created with the release App's token so its CI runs

#### Scenario: The release run starts the module image workflow
- **WHEN** `release.yml`'s `module-image-pr` job is read
- **THEN** it needs `release-please` and `publish-release`, it runs only when a release was created, and its permissions are `actions: write` and nothing else
- **AND** it has one step, with no `uses:` key: no checkout and no action
- **AND** that step runs `gh workflow run module-image.yml --ref main -f "tag=${TAG}"`, with `TAG` set from the tag of the release and `GH_TOKEN` set from the workflow token
