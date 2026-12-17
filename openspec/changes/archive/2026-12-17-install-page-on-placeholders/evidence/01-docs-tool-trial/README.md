# Trial: the docs tool on the planned tree

Run on 2026-12-17, on a scratch clone of this repository at `4d6a063a` (the tip of `main`), with
no cluster and nothing published. The clone held the planned edits: the pin, `units`, the page and
the new job.

The trial ran two times. The first run used `opm-docs` 0.12.0, the pin of the first plan. The
owner then chose 0.13.0 as the pin, and the trial ran again with 0.13.0. The section below holds
the second run, which is the one that the plan rests on. The sections after it are the record of
the first run, kept as history.

- `pins-units-workflow.diff`: the pin at `v0.13.0`, the four workflow refs, `units` in
  `docs-kit.cue`, the new job and step of `release.yml`, and the small script that names the
  deployed controller release. It is the diff of the clone of the second run. It differs from the
  diff of the first run only in the version: the pin file and the five `publish.yml` refs.

## The trial again with 0.13.0, the pin

The tool: `opm-docs` 0.13.0, the linux amd64 archive of the docs-kit release `v0.13.0` (published
on 2026-12-17, not a draft), checked against the `checksums.txt` of that release (sha256
`92f4bf9b0a42f8e07c1edf291386babfc25f9040f36166753cc678af3f809e42`). `opm-docs version` printed
`opm-docs 0.13.0`.

What changed in docs-kit between the tags `v0.12.0` (`7f15c777`) and `v0.13.0` (`73012533`), read
in a clone of docs-kit:

- `.github/workflows/publish.yml`: no change. The inputs `mode`, `tag` and `refresh-units` that
  the new job passes are the same.
- `docs/contracts.md`: two rules change, both on the pull that the site runs. The value of a
  placeholder is the bare version, or the word `edge` for an edge build; the pull fills a bundle
  name of an edge build with that word and gives a warning, where 0.12.0 stopped.
- `docs/orchestration.md`: one new sentence. The site's build of every `main` needs the release
  with the fill at `edge` before a page on a `main` holds a placeholder.
- Outside these three files: the code and the tests of the pull, the changelog, and `go.mod` and
  `go.sum` with the dependency fix. Nothing that this repository calls changes.

The clone: a copy of the clone of the first run, with `v0.13.0` in `.opm-docs-version` and in the
five `publish.yml` refs, and with the planned page of `../02-owner-page/` (ten placeholders).

1. `bash .tasks/opm-docs.sh pin-check`: `OK: every docs-kit publish.yml ref names v0.13.0.`, exit 0.
2. `opm-docs check --project opm-controller`: `opm-docs check: opm-controller OK (10 pages)`, exit 0.
3. `opm-docs build --project opm-controller --out <scratch>`: exit 0. `manifest.json` holds
   `"tool": "0.13.0"` and `"units": {"opm-controller-module": "0.2.2"}`.
4. With one more line on the page that holds `{{opm:nope.version}}`: `opm-docs check` exits 2 with
   `placeholder "{{opm:nope.version}}": unknown name "nope"; known names: cli, core, library, opm-controller, opm-controller-module, catalog-opm`.
5. A unit refresh of a real release, built locally and not pushed:
   `GITHUB_REPOSITORY=open-platform-model/opm-controller opm-docs revise --project opm-controller --tag v1.0.0-beta.13 --refresh-units --out <scratch>`
   printed `opm-docs revise: <scratch>/opm-controller 1.0.0-beta.13.1 (10 pages, 0 fix(es))`, exit 0.
   Its `manifest.json` holds version `1.0.0-beta.13`, revision 1, `"tool": "0.13.0"`, source ref
   `v1.0.0-beta.13` and `"units": {"opm-controller-module": "0.2.2"}`.
6. The same command on a tree whose `docs-kit.cue` declares no `units`: exit 2,
   `docs-kit.cue declares no units for opm-controller, so there is nothing to refresh; add units to the bundle on main`.
7. The two docs jobs of `release.yml`, read back with `yq`: `publish-docs` and the new job both
   name `publish.yml@v0.13.0`; the new job holds `needs: [module-manifest, module-publish-release]`,
   the three permissions, `mode: revision`, `refresh-units: true`, and the tag from the output of
   `module-manifest`.
   - `task cascade:wiring:check`: `cascade wiring: ok`, exit 0.
   - `task workflows:scan` with zizmor 1.33.1: `No findings to report.`, exit 0.
   - `task workflows:scan:test`: `workflows-scan test: 37 passed`, exit 0.

Every result equals that of the first run. Not run again, because none of them uses the docs
tool: the test of the version package, the script that names the controller release, and the dry
archive (items 4, 8 and 9 of the first run).

## The first run, with 0.12.0 (history)

The page of the first run was today's page with twelve placeholders. The owner then chose another
text for the page. `../02-owner-page/` holds the planned page and the same lint on it; item 3
below is the record of the first page. The refs of this run named `v0.12.0`.

### The tool

`opm-docs` 0.12.0, the linux amd64 archive of the docs-kit release `v0.12.0`, checked against the
`checksums.txt` of that release (sha256 `f200239c878ac0c7cc821ec214c5df69c4569ef882a6d8a97186aed7f32b74c5`).
`opm-docs version` printed `opm-docs 0.12.0`.

### What docs-kit 0.12.0 defines (read in its tree at the tag `v0.12.0`)

- `docs/contracts.md`, the config schema: `units?: [#Unit]: {file: *".release-please-manifest.json" | #RepoPath, key: string & !=""}`.
  The one unit name is `opm-controller-module`; another name exits 1 and names the allowed ones.
  `build` reads `file` from the tree it builds, takes the top-level `key`, and writes the version
  to `units` in `manifest.json`. A missing file, a missing key or a malformed value exits 2. The
  text names this repository's entry word for word:
  `units: "opm-controller-module": key: "modules/opm_controller"`.
- `.github/workflows/publish.yml`: the input `refresh-units` (boolean, default false) belongs to
  `mode: revision`, in place of `fix`. The run must be on `refs/heads/main`. It runs
  `opm-docs revise --project <project> --tag <tag> --refresh-units`.
- `docs/contracts.md`, "Refreshing units": the revision keeps the fixes of the newest published
  revision, and reads `units` from the checkout of `main` that the run is in. It exits 2 when the
  docs config on `main` declares no `units`, and stops with "units already current" when the
  newest revision holds the same values. The newest published revision must be signed.
- `docs/contracts.md`, the pull: a bundle name (`cli`, `core`, `library`, `opm-controller`,
  `catalog-opm`) takes the version of that project's bundle in the site version; the unit name
  `opm-controller-module` takes the `units` entry of a bundle of the site version. The fill is a
  plain text replace. A leftover `{{opm:` stops the pull.
- `internal/pull/placeholders.go`: a bundle at `edge` gives no value for its bundle name, and the
  pull stops with "the value is edge, not a version". A unit is filled from an edge bundle too.
- `docs/orchestration.md`: the site moves its `opm-docs` first, "since a bundle that records
  `units` is refused by an older tool"; then a repository moves `.opm-docs-version` and every
  `publish.yml@` ref together; then its pages may carry placeholders. It names this repository:
  it "adds `units` to its `docs-kit.cue` and, on a module release, dispatches `publish.yml` in
  revision mode with `refresh-units: true`".

### What ran, and what it printed

1. The pin alone (`.opm-docs-version` at `v0.12.0`, the four `publish.yml@v0.12.0` refs), on
   today's pages:
   - `bash .tasks/opm-docs.sh pin-check`: `OK: every docs-kit publish.yml ref names v0.12.0.`
   - `opm-docs check --project opm-controller`: `opm-docs check: opm-controller OK (10 pages)`, exit 0.
2. With `units` in `docs-kit.cue`:
   - `opm-docs check`: OK, 10 pages, exit 0.
   - `opm-docs build --project opm-controller --out out`: `manifest.json` holds
     `"units": {"opm-controller-module": "0.2.2"}`, the value of the key `modules/opm_controller`
     in `.release-please-manifest.json`.
3. With the planned page (twelve placeholders: six `opm-controller`, four `opm-controller-module`, two `catalog-opm`):
   - `opm-docs check`: `opm-docs check: opm-controller OK (10 pages)`, exit 0.
   - With one more line that holds `{{opm:nope.version}}`: the check stops with
     `placeholder "{{opm:nope.version}}": unknown name "nope"; known names: cli, core, library, opm-controller, opm-controller-module, catalog-opm`.
4. The test of the version package on the planned page: `go test ./internal/version/` fails,
   `TestInstallPageNamesThisRelease: ... no x-release-please-start-version block`. The test
   cannot stay once the blocks are gone.
5. A unit refresh of a real release, built locally and not pushed:
   `GITHUB_REPOSITORY=open-platform-model/opm-controller opm-docs revise --project opm-controller --tag v1.0.0-beta.13 --refresh-units --out <scratch>`
   printed `opm-docs revise: <scratch>/opm-controller 1.0.0-beta.13.1 (10 pages, 0 fix(es))`, exit 0.
   Its `manifest.json` holds version `1.0.0-beta.13`, revision 1, source ref `v1.0.0-beta.13` and
   `"units": {"opm-controller-module": "0.2.2"}`. The page of that revision is the page of the
   tag: it holds no placeholder. The published bundle `1.0.0-beta.13.0` was built by `opm-docs`
   0.7.1, so a refresh also works on a release from before this change. Without the variable
   `GITHUB_REPOSITORY` the command refuses: it checks the signature of the published revision for
   the repository it runs for.
6. The same command on a tree whose `docs-kit.cue` declares no `units`: exit 2,
   `docs-kit.cue declares no units for opm-controller, so there is nothing to refresh; add units to the bundle on main`.
7. The new job in `release.yml`, read back with `yq`: `needs: [module-manifest, module-publish-release]`,
   the three permissions, `publish.yml@v0.12.0`, `mode: revision`, `refresh-units: true`, and the
   tag from the output of `module-manifest`.
   - `task cascade:wiring:check`: `cascade wiring: ok`.
   - `task workflows:scan` with zizmor 1.33.1: `No findings to report.`
   - `task workflows:scan:test`: `workflows-scan test: 37 passed`.
   - The step that names the controller release carries `continue-on-error`, so a failed read
     never holds the module release. The scan, its tests, the wiring check and the workflow tests
     of the manifest renderer were run again with it, with the same results.
8. The script `hack/controller-module/controller-tag.sh`: prints `v1.0.0-beta.13` on today's tree
   and `v1.0.0-beta.10` on the controller package of the tag `opm_controller-v0.1.2`; exit 1 on a
   version that is no release version; exit 2 on a missing file. `shellcheck` reports nothing.
9. A dry archive of `add-registry-auth` on the clone, with every box ticked:
   `openspec archive add-registry-auth -y` adds six requirements to `controller-module` and creates
   `controller-registry-credentials` with four. `openspec validate --specs --strict` then fails
   on one thing: the Purpose of the new spec is the placeholder sentence that the archive writes.

## What this trial does not show

- The fill at the site. `opm-docs pull` fills the placeholders, in the site's build. docs-kit
  tests it.
- A run of the new job on GitHub. No test of this repository can start a workflow.
- A cluster. No command of the page was run.

## Facts of other repositories, read on 2026-12-17

- The site pins `opm-docs` 0.11.0 on its `main` (`site/Dockerfile`). Its site version `v1.0` takes
  the cli release as the anchor, pins `opm-controller` to what that cli release pins, and takes
  `catalog-opm-docs` at its major 4 (`site/bundles.cue`).
- docs-kit: `v0.12.0` is the newest release. The change that fills an edge bundle with the word
  `edge` is planned and in build; it will be 0.13.0. It changes only the pull. (It was released
  later on the same day: see `../02-owner-page/README.md`.)
- The cli `v1.0.0-beta.18` pins the controller module 0.2.2, which deploys the controller
  `v1.0.0-beta.13` (`internal/controller/pin.go`). Its help of `--version` reads
  `X.Y.Z pins, vN floats`. A rollout that times out returns an error before the Platform is made
  (`internal/controller/install.go`).
- The library `v1.0.0-beta.14`, which the controller pins: a module with no core at the kernel's
  major fails with "lists no ... in its dependencies" (`opm/errors/module_core.go`); a catalog on
  another core major than its platform is named in the cause of a failed render
  (`opm/errors/core_mismatch.go`).
- The controller module: the value `registryAuth.secretName` is in every release from 0.1.2 on
  (the changelog of the module, 0.1.2).
- GitHub's Latest release of this repository is `v0.7.5` today. The controller release
  `v1.0.0-beta.13` attaches no `install.yaml`; the module release `opm_controller-v0.2.2` does.

## Facts of the public issue open-platform-model/opm-controller#382, read on 2026-12-17

The issue records a rehearsal of the move of a cluster, on a throwaway kind cluster, with the
controller 1.0.0-beta.10 and 1.0.0-beta.13 and the catalog 4.8.0 and 4.9.0:

- The Platform reports `Generated`, not `BuildFailed`, with a catalog on another core major.
- Both orders work. Controller first is better: the first failure names the cause, and the new
  controller judges the Platform edit.
- Under the new controller, a module on core major 2 fails with "lists no" core at major 1.
  "output is not concrete" comes only from the old controller with the catalog 4.9.0.
- It asks to correct the pages and to add a note in the next release, and names step 3 of the
  install page. A released changelog entry is never rewritten.

One mix was not seen in the rehearsal: the controller on core 1, the catalog 4.8.0 and a module
on core 1. The library names the catalog in the cause of that failed render (above); the
instance reason was not read on a cluster.
