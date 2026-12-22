## Context

GitHub runs the workflow file of the pushed branch, so `v1` carries its own copy of each workflow.
Keeping the files equal on both branches lets a workflow fix move between them without conflicts.
No reconcile phase, API type or controller code changes.

## Decisions

- `v1` is named in each place. No `v*` pattern, so a new release branch is a deliberate edit.
- `.github/scripts/release-line.sh` decides both questions (may this branch release this version,
  is this tag the latest) from the tags and branches of `origin`, with no token. The same copy is
  used by the other OPM repos.
- Docs: docs-kit's `publish.yml` publishes only from `refs/heads/main`, so a job on `v1` starts
  `docs.yml` on `main` with the job token and `actions: write`. Rejected: publishing from `v1`,
  which the signature check of the site refuses.
- `image.sh` refuses a controller tag that is not on the branch of the run. Without it, a dispatch
  on `main` with a tag of `v1` would move the module of `main` to a controller of another branch.
- `publish-fixtures.yml` stays on `main`. The checks of a pull request seed the fixtures from the
  tree, and a controller release publishes them. Publishing from two branches would let either
  take a fixture version that the other then reuses with other content.

## Risks

- A release of an older major can start while a release of a newer one runs, since the concurrency
  group is per branch. Both answers about `latest` are read from the tags, which release-please
  creates before the jobs. One window stays: a 1.x run that reads the tags just before the next
  major is tagged, and pushes its image after it, takes `latest` back. Check `latest` by hand on the
  day a new major is final.
- The release-gate statuses of the cascade are read for pull requests into `main` only. A release
  pull request into `v1` gets none. They are warnings, not required checks. The fix belongs to the
  `.github` repository.
- The Environments `release` and `cascade` must admit `v1` before its first push releases. That is
  a setting of the repository, not a file of this change.

## Seam map

Settled by the existing script tests. `release-line.sh`: its offline test. `image.sh`: its offline
test. The workflow shapes: `task workflows:scan:test` and `task cascade:wiring:check`.

## Interface sheet

`release-line.sh check <branch>` and `release-line.sh latest <tag>`. `docs.yml` input
`refresh-units` (boolean, default false).

## Libraries

None.

## Docs

`README.md`, `docs/site/start/install-the-controller.md`, `AGENTS.md`, `references/`.
