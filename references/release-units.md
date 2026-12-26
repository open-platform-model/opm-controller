# Release units, commit types and the beta line

Covers which commit type releases the controller, the two release units (controller and controller module), the beta rule for breaking changes, the release gates, and versions on `docs/site/` pages. The cascade workflows and pins are not covered here.

## Contents

- Commit type decides the release
- Two release units
- Release branches
- Module release gate and bot PRs
- Stable line
- Beta line
- Release gate G1 and immutable releases
- Versions on site pages
- Pitfalls
- Check before you finish

## Commit type decides the release

release-please hides `docs`, `chore`, `test`, `ci` and `build` (`release-please-config.json`). `feat`, `fix`, `deps`, `perf`, `revert` and `refactor` release. Reason (owner decision 2026-10-01, workspace `RELEASING.md`): a docs-only commit must not cut a controller release that cascades into the cli.

| Commit type | Releases the controller |
| --- | --- |
| `feat`, `fix`, `deps`, `perf`, `revert`, `refactor` | yes |
| `docs`, `chore`, `test`, `ci`, `build` | no |

- An OPM `go.mod` bump (library) is `fix(deps)`, because it changes the image.
- A Dependabot third-party Go bump stays `build(deps)` and releases nothing. A human retitles it `fix(deps)` only for a security fix the image must ship (`.github/dependabot.yml`).
- `config/samples/*`, `hack/*`, `test/fixtures/*` and `internal/source/testdata/*` are not part of the controller install artifact. A pin bump there is `test(fixtures)` and must not release the controller.
- `.opm-cli-version` moves as `ci(deps)` and releases nothing.

## Two release units

| Unit | Tag | Changelog | Version rule |
| --- | --- | --- | --- |
| Controller | `vX.Y.Z` | root `CHANGELOG.md` | stable line from `v1.0.0`, beta line before it; see below |
| Controller module `modules/opm_controller` | `opm_controller-vX.Y.Z` | `modules/opm_controller/CHANGELOG.md` | 0.x rule while the path is the v0 major: a break raises the minor, everything else the patch. On the v1 path, the stable rule: a break raises the major, a feature the minor, everything else the patch |

Each unit has its own release PR (`separate-pull-requests`). The controller package excludes `modules/opm_controller`.

- **A PR that changes the module changes nothing else.** Otherwise its squash commit releases both units. The exception is a move of the kernel across a core major: that PR moves the module's pins too, with the `cue` module commands (`cue mod get`, then `cue mod tidy`), because the module must build on the core of the kernel that renders it.
- **One forced exception:** a CRD or RBAC change must regenerate `zz_generated*` in `modules/opm_controller/` in the same PR (`task controller-module:drift` in `test.yml`). That commit lands in both changelogs and opens a module release PR. The release gate holds that PR until a controller release carrying the same `config/` reaches the module.
- **Tooling outside `modules/`** (`hack/controller-module/**`, including the defaults that shape the module's install data) belongs to the controller package. Commit it as `ci` or `build`, never `fix` or `feat`, or it cuts a controller release and no module release.
- **Commits under `modules/`** release the module only. Use `feat(module)`, `fix(module)` or `fix(deps)` for a change the module's users receive; use `build`, `test` or `docs` for one they do not.
- The module names one controller release by version, tag and digest in the module's `controller/` package, never below the minimum-controller-version file in `hack/controller-module/` (the first controller that refuses to reconcile its own instance). The render test refuses an older one.
- The module's core and catalog pins move only through `task -x deps:cascade:module` and its `module/deps` PR, never through `task deps:cascade`. The one exception is the move of the kernel across a core major, above. A pin that changes the rendered Deployment selector fails the render test.

## Release branches

`release.yml` is one file for `main` and `v1`. A push to either releases from that branch.

- `v1` releases major 1 only. `main` releases no major that has a branch of its own, so once `v1` exists, `main` releases again with its first breaking change. `.github/scripts/release-line.sh check` refuses any other version, in `Lint` on every pull request and in `release.yml` before release-please.
- A fix lands on `main` first, then on `v1` as a cherry-pick in its own pull request. When `main` no longer has the code, it goes to `v1` directly and the pull request says so.
- The image tag `latest` and GitHub's Latest mark go to the highest final version only (`release-line.sh latest`).
- A release on `v1` starts `module-image.yml` on `v1`. It opens its pull request into `v1` from `module/controller-image-v1`.
- Docs bundles publish from `main` only. A release on `v1` starts `docs.yml` on `main` with the controller tag.
- On `v1` the pins move by hand: the cascade receivers (`deps-cascade.yml`, `module-deps.yml`) work on `main` only. Dependabot opens no pull request for `v1`.
- `publish-fixtures.yml` runs on `main` only. A fixture changed on `v1` reaches GHCR with the next controller release of `v1`; give it a version that `main` does not use.

## Module release gate and bot PRs

The rules below name `main`; they hold the same way on `v1` for its own tree.

- Module releases wait while `main`'s `config/` differs from the controller release the module deploys. `task controller-module:release-check` (a `Lint` step on the module's release PR) refuses them until the image PR of a controller release carrying that `config/` merges.
- The module's release PR gains an identity-advance commit from `release.yml` (`opm module version set`, the only writer of the module version). Wait for it before merging.
- Only the `module-publish` job of `release.yml` publishes `opmodel.dev/modules/opm_controller`. It lands at `ghcr.io/open-platform-model/opmodel.dev/modules/opm_controller`; `publish.sh` takes every reference from `cue mod resolve`, and `task controller-module:publish:test` checks them offline. A module release is published with `make_latest=false` (enhancement 0021, the controller install artifact is a registry module on its own version train).
- The install manifest is rendered by the renderer under `hack/controller-module/manifest` (`go run ./hack/controller-module/manifest/cmd`), with the kernel that `go.mod` pins. No opm CLI renders it, in the `controller-module.yml` proof or in the release. A bump of library can change the manifest, so a `go.mod` or `go.sum` change starts the proof. A recovery run uses the tag's renderer, with `main`'s order and image checks.
- Every controller release opens or updates the `module/controller-image` PR (`fix(deps)`, or `fix(deps)!` for a breaking controller release). The release run starts a run of `module-image.yml` by dispatch and does not wait for it; a failed run shows under the workflow "Controller module image PR". A dispatch of `module-image.yml` by hand with the release tag, on the branch that holds the tag (`--ref`), recovers it.
- `module-deps.yml` runs `task -x deps:cascade:module` on the same `upstream-released` dispatch (dry while `CASCADE_DRY_RUN` is not `false`).
- The bot PR script in `hack/controller-module/` pushes both bot branches with the release App token. It and the two `publish` jobs write plain files only and refuse a symlink, a hard link or a mode change.
- A module draft stranded by a broken script at its tag: dispatch `release.yml` with `module_tag=opm_controller-vX.Y.Z`, on `main` or `v1`, whichever holds the tag. Only the module jobs run, with that branch's scripts against the tag's tree; "Re-run failed jobs" would replay the tag's script. The dispatch has its own concurrency group per tag, so it never replaces a pending push run. Dispatch only when no Release run is queued or running.

## Stable line

From `v1.0.0` the controller is a stable line that releases from the branch `v1` (`prerelease: false` on the package `.`). On `main` the setting is `prerelease: true`, so the first breaking change there gives `2.0.0-beta` and not `2.0.0`. Never cherry-pick that setting to `v1`. On `v1`:

- A `feat` proposes the next minor, `fix` and the other releasing types the next patch, and `!` in the PR title the next major.
- The cli refuses to apply against a controller whose MAJOR.MINOR is newer than its own. A user who upgrades the controller to a new minor also needs a cli of that minor.
- From `1.6.0` on the library, the controller with its install module, and the cli have the same MAJOR.MINOR; the last number can differ. A new minor of one is a new minor of all three, in that order. When the commits give another number, set `release-as` for both packages, also when nothing else changes.

## Beta line

The beta rules of this section held up to `v1.0.0`; its last item, on a forced version and the squash merge, still holds. From its first beta, a prerelease line (`opmodel.dev/core@v2`, library, cli, opm-controller) is on the path to GA.

- A breaking change is allowed during beta only as `!` in the PR title (`feat!:`). The squash commit carries only the title (`squash_merge_commit_message: BLANK`), so the title is the CHANGELOG entry. The migration note goes in the PR body, which that entry links.
- It advances the `-beta.N` counter and never moves the module path to a new major.
- Stable lines (`opmodel.dev/catalogs/opm@v4` and the module fleets) keep the normal SemVer rule: a break is a new major. A core beta break that would force a catalogs/opm major needs owner sign-off.
- GA drops the suffix: `prerelease: false` plus a visible carrier commit per package, in dependency order.
- A controller `feat!` that the released cli cannot drive merges only after the cli release that can drive it.
- No minor or major hop (such as a `release-as` of `1.1.0-beta.1`) during beta: every controller release stays `1.0.0-beta.N`, so the cli's MAJOR.MINOR controller-version ceiling never refuses.
- A forced version is a `release-as` key in `release-please-config.json`, set by a normal PR and removed by the next PR once that release is cut. A `Release-As:` footer never reaches `main`. Merge by squash only: `gh pr merge --squash --subject "<PR title> (#N)" --body ''` (until the owner applies the Merge settings of workspace `RELEASING.md`).

## Release gate G1 and immutable releases

- A release PR must pass `task deps:release-check` (G1, workspace `RELEASING.md`). It runs as a step of the `Lint` job (`lint.yml`) on the controller's `release-please--*` PRs, not the module's, whose pins its own gate checks. It fails when the release would ship a `go.mod` `replace`, a pseudo-version or untagged OPM Go pin, a `-0.dev.` pin in a published fixture's `cue.mod`, or a tracked `cue.mod/local-module.cue`.
- Keep the job name `Lint` unique: the ruleset on `main` is to require that check.
- Tags are immutable (workspace `references/releases.md`; ADR-018). A release is a draft until the `publish-release` job of `release.yml` makes it public, after every asset is attached. `:vX.Y.Z` on GHCR is written only when absent.
- Before publish, recover a failed run with "Re-run failed jobs", never "Re-run all jobs". Re-running all re-runs release-please, which skips every downstream job and strands the draft. After publish, release the next version.

## Versions on site pages

A page in `docs/site/` names the current version of an OPM project (the release that the page tells the reader to install or that the site shows) through a docs-kit placeholder, never as a number (`references/docs-bundles.md` has the form and the names). A fixed version that stays true is written as a number: a threshold such as "from `4.9.0` on", or a release of the past.

- No site page is in `release-please-config.json` `extra-files`, and none holds a release-please block. The release PR rewrites no site page.
- The site fills each placeholder from the bundle of the release, so a released bundle names its own release.
- Tests in `test/docs/` and `internal/version/` enforce this for the install page under `docs/site/start/`.

## Pitfalls

- A squash commit that touches `modules/` and anything else releases both units.
- "Re-run all jobs" after a failed release strands the draft.
- `hack/controller-module/**` committed as `fix` or `feat` cuts a controller release and no module release.
- A site page that names the current version as a number goes stale at the next release. Use a placeholder. A fixed threshold or a past release stays true as a number.
- A `Release-As:` footer is ignored; use a `release-as` key in a normal PR.

## Check before you finish

- [ ] The commit type matches the table above for every path the PR touches.
- [ ] A module PR changes only the module (or the forced `zz_generated_*` pair).
- [ ] A breaking change has `!` in the PR title and a migration note in the body.
- [ ] A site page that names the current version does it through a placeholder, not a number.
