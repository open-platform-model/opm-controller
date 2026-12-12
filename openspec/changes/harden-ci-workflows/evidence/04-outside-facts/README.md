# Facts read outside the repository

Read on 2026-12-12 with read-only calls. Nothing here was run against GitHub with a write.

## The module image job and the release App key

- The release run 39947486179 (push to `main`, 2026-10-23T11:38:24Z, commit `a201ee2f`) failed in
  the job "Open the controller module image PR / Open or update the module image PR": the App
  token step got an empty key ("private-key must be non-empty").
- At that commit `module-image.yml` declared `environment: release` on its `publish` job and
  `workflow_call` with no secret, and the calling job passed no secret.
- The Environment `release` held `RELEASE_APP_PRIVATE_KEY` then: the secret was created on
  2026-10-05T07:15:36Z and not changed since. Its only rule is a branch policy (`main`). No
  repository secret and no organization secret of that name is visible to the repository.
- `module-image.yml` passed twice when it was started by dispatch (runs 39562668636 on
  2026-10-21 and 40026739740 on 2026-10-23).

The GitHub docs explain the failure (source: the `github/docs` repository,
`content/actions/how-tos/reuse-automations/reuse-workflows.md`):

> To use an environment secret in a reusable workflow, set `environment` on the job in the reusable
> workflow. The job that calls the reusable workflow can't use the `environment` keyword.

> The caller workflow must still pass the secret. Use `secrets: inherit` or pass the secret by
> name, for example `MY_SECRET: ${{ secrets.MY_SECRET }}`. You can pass a secret by name even if it
> only exists in the environment.

> If the caller workflow doesn't pass an environment secret, the secret resolves to an empty string
> in the reusable workflow. The workflow run doesn't show an error.

So the spec of this repository states a reading that GitHub does not follow: a called job that
declares the Environment does not read the key "itself". The repair of the docs (the caller passes
the key by name) is refused by the wiring check of this repository; see `../02-fixed-tree`.

## A dispatch started with the workflow token

Source: `data/reusables/actions/actions-do-not-trigger-workflows.md` of `github/docs`. Events that
the default `GITHUB_TOKEN` causes start no workflow run, with this exception:

> `workflow_dispatch` and `repository_dispatch` events always create workflow runs

The REST call that starts a dispatch needs the grant `actions: write`. A dispatch on the ref `main`
runs with `github.ref` `refs/heads/main`, which the `publish` job of `module-image.yml` and the
branch policy of the Environment ask for.

## The App token action

`actions/create-github-app-token` at `64ab729a` (v3.3.0), `action.yml`: with no `owner`, the token
is for the current repository only. Without a `permission-<name>` input the token holds every
permission of the installation. The App `opm-release-please` holds `contents: write`,
`issues: write`, `pull_requests: write` and `metadata: read`.

The library repository gives its release-please step an App token that names `contents: write` and
`pull-requests: write` only (`.github/workflows/release.yml` on its `main`, since the commit
`58f81515` of 2026-10-04). It released `v1.0.0-beta.9` on 2026-10-09 and `v1.0.0-beta.10` on
2026-10-23 with it. It is the same App and the same action.

## A fetch with no stored credential

Run on 2026-12-12 with an empty git config and no credential helper:
`git fetch --no-tags --depth=1 https://github.com/open-platform-model/opm-controller.git main`
exits 0, and `git ls-remote --tags` of the library repository answers. Both repositories are
public. So a job whose checkout stores no credential can still fetch a ref of `origin` and read the
tags of another repository of the organization.

## Dependabot and images

- The `docker` ecosystem reads Dockerfiles, and YAML files that hold `apiVersion` and `kind`
  (`dependabot-core`, `docker/lib/dependabot/shared/shared_file_fetcher.rb`). A workflow file has
  neither key, so the image of a workflow service is not kept up to date.
- Its parser reads a tag with a digest (`TAG_WITH_DIGEST` in
  `docker/lib/dependabot/docker/file_parser.rb`).
- The `github-actions` ecosystem does not update Docker Hub or GHCR references (the docs list this
  as a caveat).
- Not read: whether the parser accepts a `FROM` line with `--platform=$BUILDPLATFORM` before the
  image.

Index digests on 2026-12-12 (the sha256 of the raw index, read with `skopeo inspect --raw`):

| Image | Digest |
| --- | --- |
| `registry:2` | `sha256:a3d8aaa63ed8681a604f1dea0aa03f100d5895b6a58ace528858a7b332415373` |
| `golang:1.27.3` | `sha256:e519d3b0a5b285e5aa53ab9eef02bc6bbb9cb04608389b743a136a9ce75f0d1e` |
| `gcr.io/distroless/static:nonroot` | `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5` |

The build reads them again; these three show that each tag resolves to a multi-platform index.

## The linter plugin

`go list -m -versions sigs.k8s.io/logtools` ends at `v0.11.0`: that is what `latest` in
`.custom-gcl.yml` means today.

## The required checks of `main`

The repository ruleset `main` requires two checks, `Lint` and `OpenSpec`. Both are jobs of
`.github/workflows/lint.yml`.

## Open pull requests that touch workflows

| Pull request | What it changes | Lines of this change |
| --- | --- | --- |
| 341 | the `uses:` line of the four App token steps (v3.3.0 to v3.4.0) | this change adds inputs three lines below each; the hunks do not touch |
| 342 | the `uses:` line of `actions/setup-go` in seven workflows | this change adds a `with:` input to the checkout step above; the hunks do not touch |
| 334 | the `uses:` line of `docker/login-action` | none |
| 345, 346 | `anchore/sbom-action`, `sigstore/cosign-installer` | none |
| 339 (release) | the module's release files | none |
