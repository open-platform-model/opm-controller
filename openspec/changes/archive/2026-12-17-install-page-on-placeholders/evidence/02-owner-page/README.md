# The page text that the owner chose, and the planned page

Written on 2026-12-17, with no cluster and nothing published.

- `install-the-controller.md`: the planned install page, whole. The build writes
  `docs/site/start/install-the-controller.md` with exactly this text.

## Where the text comes from

The owner reviewed a shorter text of the whole install page in October 2026. It rewrites every
step in fewer words, and it holds the step for a private registry. On 2026-12-17 the owner chose
that text for this change: "The whole draft: every step in its rewritten, shorter words, plus
what this change adds", with the note "it reads better".

The text was written from the page of the release `v1.0.0-beta.10`. Since that release the page on
`main` changed in two ways only (`git log -- docs/site/start/install-the-controller.md`):

- Three release commits moved the controller version in the two release tool blocks.
- `f6ca33a6`, the build on core 1.2.0, changed one sentence of step 3: a published build of the
  opm catalog, `4.9.0` or later, and what an older build gives.

So today's page holds one fact that the owner's text does not: the catalog build that the
controller needs. This change adds it, in the corrected form of the design.

## The planned page against the owner's text

The planned page is the owner's text, word for word, with fifteen replacements. The design lists
them in groups, with the reason of each. Each replacement matched the text exactly once. After
them the page holds no `<module version>`, no `<controller version>`, no `<catalog version>` and
no section "Versions".

The planned page holds ten placeholders: four of the controller, four of the controller module
and two of the catalog.

## Facts that the corrections rest on

- A release of the controller module is published with `make_latest=false`: it never takes the
  Latest mark of the repository (`.github/scripts/release-guard.sh`, the comment at its head).
- GitHub's Latest release of this repository is `v0.7.5` today, and it attaches an `install.yaml`.
  The controller release `v1.0.0-beta.13` attaches no `install.yaml`; the module release
  `opm_controller-v0.2.2` attaches one. So the Latest link serves an old manifest today, and
  after a stable controller release it serves that old manifest or nothing. In both cases it
  never serves the manifest of a module release.
- The `install.yaml` of `opm_controller-v0.2.2` holds one line with `image:`, of the form
  `ghcr.io/open-platform-model/opm-controller:v1.0.0-beta.13@sha256:<digest>`. So `grep 'image:'`
  shows the digest that `cosign verify` takes.
- The reasons that the text names are constants of `internal/status/conditions.go`:
  `PlatformNotReady`, `ApplyFailed`, `DriftCheckForbidden`, `ImpersonationFailed`, `BuildFailed`,
  `ResolutionFailed` and `RenderFailed`.
- The two log lines that the text names are in the code: `Starting opm-controller`
  (`cmd/main.go`) and `Flux source CRDs not installed; ModulePackage source watches disabled`
  (`internal/controller/modulepackage_controller.go`).
- The three conditions that the step for a private registry loses held only while an opm release
  pinned a module without the value `registryAuth.secretName`. The value is in every module
  release from 0.1.2 on, and every opm release on core 1 pins a later one (the trial of
  `../01-docs-tool-trial/README.md`).

Not checked: the text sentence by sentence against the code of the cli. It was compared with
today's page, which states the same facts in more words, and with the points above.

## The docs tool on the planned page

On the scratch clone of `../01-docs-tool-trial/README.md`, with the planned page in place of the
page of that trial:

- `opm-docs` 0.12.0, `opm-docs check --project opm-controller`:
  `opm-docs check: opm-controller OK (10 pages)`, exit 0.
- `opm-docs` 0.13.0, the linux amd64 archive of the docs-kit release `v0.13.0`, checked against
  the `checksums.txt` of that release (sha256
  `92f4bf9b0a42f8e07c1edf291386babfc25f9040f36166753cc678af3f809e42`):
  - `opm-docs check --project opm-controller`: `opm-docs check: opm-controller OK (10 pages)`, exit 0.
  - `opm-docs build --project opm-controller --out <scratch>`: exit 0, and `manifest.json` holds
    `"units": {"opm-controller-module": "0.2.2"}`.
  - The unit refresh, `opm-docs revise --refresh-units`, was not part of this run. It ran with
    0.13.0 later, when the owner chose 0.13.0 as the pin: see the second run in
    `../01-docs-tool-trial/README.md`.

## Facts of other repositories, read on 2026-12-17

- docs-kit released `v0.13.0` on 2026-12-17. Its notes hold one feature, "fill a version
  placeholder of an edge build", and one fix, "patch GO-2026-7052 in x/net and the Go toolchain".
  The fix is in no release before it.
- The site's move of its pin to `opm-docs` 0.13.0 is an open draft pull request.
