# Proposal

## Why

The install page of the controller names versions by hand, and three of them are wrong or will be
wrong at the stable release. The kubectl path names the module release `opm_controller-v0.1.0`;
the newest is 0.2.2. The page says that every v1.0.0 controller release is marked Pre-release, and
it names the forms `0.2.0` and `v0` of the module version, which hold only for major 0 of the
controller module. The controller version sits in two release-please blocks that a test and two
spec requirements guard, so the release tool rewrites the page at each release.

docs-kit 0.12.0 gives a better way. A page writes `{{opm:<name>.version}}`, the site fills it when
it pulls the docs bundles, the lint refuses an unknown name, and a bundle records the version of a
unit that has no bundle of its own: the controller module. This repo pins docs-kit 0.7.1 and uses
none of it.

Three more faults of the page are fixed in the same pull request, by the owner's word:

- Step 3 says that an older catalog build gives `BuildFailed`. A rehearsal on a throwaway cluster
  saw the Platform report `Generated` in every mix of controller and catalog; only the instances
  fail (open-platform-model/opm-controller#382).
- No page says what a cluster from the core 2 line must do. The owner asked for three sentences
  and a link to the release notes, and no page of its own.
- The page does not explain the released module value `registryAuth.secretName`. The change
  `add-registry-auth` is still active: its code, tests and README merged, and only its docs
  section is open.

The owner also chose a new text for the whole page. It is the shorter text that the owner
reviewed in October 2026: every step in fewer words, with the step for a private registry in it.
The owner chose it on 2026-12-17, because it reads better. So the page is not edited sentence by
sentence: it is written whole from that text, with the placeholders, two corrected facts and the
parts above.

## What Changes

- The docs-kit pin moves from 0.7.1 to 0.13.0, in `.opm-docs-version` and in the four
  `publish.yml@` refs.
- `docs-kit.cue` declares the unit `opm-controller-module`, so each build of the bundle records
  the version of the controller module from the release manifest.
- A release of the controller module starts a docs revision that refreshes that record, for the
  controller release that the module deploys. A new job of `release.yml` calls docs-kit's
  `publish.yml` for it, and a small script names the controller release.
- The install page takes the text that the owner chose. Every step says the same thing in fewer
  words, and facts that only today's longer page states go. The design lists each of them.
- The install page names the controller release, the module release and the catalog build through
  the placeholders `opm-controller`, `opm-controller-module` and `catalog-opm`. They take the
  place of the versions that the owner's text asked the reader to fill in by hand.
- The page is worded for a stable release: no sentence on a Pre-release mark, the generic forms
  `X.Y.Z` and `vN` of the module version, and a warning on GitHub's Latest link whose reason
  stays true after a stable release.
- Step 3 says what a catalog on another core major really shows.
- Step 1 gains three sentences for a cluster from the core 2 line, with a link to the releases.
- The page gains a step for a private registry, step 6 of the owner's text. The change
  `add-registry-auth` is archived, which brings its ten requirements into the main specs.
- The kubectl path of step 1 changes with the text: download the manifest, read its image line,
  verify the signature, apply the file.
- Removed: the two release-please blocks of the page, the page's entry in
  `release-please-config.json`, the test `TestInstallPageNamesThisRelease`, the two requirements
  on the blocks, and the reference text on them. One more requirement goes: the cascade spec
  still says that `task deps:cascade` warns about version drift on the install page, and the task
  has had no such check since the sample versions left the page.

Out of this change: the README of the repo (it names no OPM version), the diagnostics page, every
other page of the docs, both changelogs (a released entry is never rewritten), and the sample
outputs of the page, which a later run on a throwaway cluster replaces. The pull request refers to
open-platform-model/opm-controller#382 and does not close it: the issue also asks for a note in
the next release, and this change makes no release note. The comment of the cascade script
`.tasks/cascade/cascade.sh` also stays: it still says that release-please markers own the page's
versions. The org repo records a checksum of the script for this repo, so a change of the script
must move the cascade pin in the same pull request. The comment is corrected with the next move of
the pin (open-platform-model/opm-controller#384).

## Capabilities

### New Capabilities

None. The capability `controller-registry-credentials` reaches the main specs through the archive
of `add-registry-auth`, with the requirements of that change.

### Modified Capabilities

- `docs-bundle`: the bundle records the version of the controller module; a module release
  refreshes it; the install page names its versions through placeholders and is true for a stable
  release and for a move from the core 2 line.
- `release-automation`: the release config rewrites the version constant and no site page; the two
  requirements on the release-please blocks of the install page go.
- `deps-cascade`: the requirement on install page drift goes.

## Impact

- Affected API types and reconcilers: none. No Go code of the controller changes, and no file
  under `modules/opm_controller/`.
- Files: `.opm-docs-version`, `.github/workflows/docs.yml`, `.github/workflows/release.yml`,
  `docs-kit.cue`, `release-please-config.json`, `docs/site/start/install-the-controller.md`, a new
  script `hack/controller-module/controller-tag.sh`, the
  two reference files on the docs bundle and the release units, `AGENTS.md` (its Layout row names
  the folder `test/docs`), and the main specs that the archive of `add-registry-auth` writes.
- Tests: one test file changes and five are new.
- Release class: none. The change ships no image and no module. After GA it would be no release
  either: every commit type of it is hidden. The title of the pull request is
  `docs(site): name versions through placeholders on the install page`, and the page reaches
  readers with the controller 1.0.0.
- Other repositories: the site must pin `opm-docs` 0.13.0 or later before this change merges. A
  bundle that records `units` is refused by an older `opm-docs`, and only 0.13.0 fills a
  placeholder in the build of every `main`. docs-kit released 0.13.0 on 2026-12-17, and the
  site's move of its pin is an open pull request. The design gives the order.
- Tracker: open-platform-model/.github#38.

## Enhancement

None.

## User stories

- As a reader of the install page, I want the versions on it to be the released ones, so that a
  command I copy works.
- As a reader with a cluster on the core 2 line, I want the order of the move, so that I know
  which failure to expect and that my workloads keep running.
- As a reader with modules in a private registry, I want the step that gives the controller a
  login, so that I do not have to find the value in the module's README.
- As a maintainer, I want no version of a page to depend on the release tool, so that a release
  pull request rewrites one constant and nothing else.
- As a maintainer of the site, I want the bundle of a controller release to name a module release
  that deploys it, so that the page shows a pair that exists.
