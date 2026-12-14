# Design

## Context

See `proposal.md` for the motivation. The state of `main` that shapes the design:

- The controller requires library `v1.0.0-beta.10`, whose kernel builds on `opmodel.dev/core@v2.0.0-beta.4`. No Go file outside the tests names the core path: the core major of the kernel, of each generated platform and of each instance comes from library.
- 14 tracked `cue.mod/module.cue` files pin core 2: six fixture modules, two fixture catalogs, four modulepackages, the install module `modules/opm_controller`, and the test module of the install module's release gate. `cue` resolves all of them but the last, whose deps nothing imports.
- The fixtures are published with the cli release that `.opm-cli-version` names (`v1.0.0-beta.14`, a kernel on core 2), to GHCR on merge and into a job-local registry in the tests of a pull request.
- The cascade task has one core key, `COREKEY` in `.tasks/cascade/cascade.sh`, for the repo scope and for the scope of the install module. It stops on a module file with no dependency under that key. The org workflow repo holds a copy of the pin reader and the sha256 of four cascade files.
- `.cascade-hold` holds the catalog pin at 4.8.0. `.cascade-frozen` lists two test files that name catalog `4.0.0` as a published build older than the fixtures'.
- A pull request that changes the install module changes nothing else by the repo's rule, because one squash commit otherwise releases both units.
- The install manifest is rendered by the repo's own renderer (`hack/controller-module/manifest`), with the kernel that `go.mod` pins. No opm cli renders it: not the check "Install manifest on a fresh cluster", which starts on a change of `go.mod`, `go.sum` or the install module, and not the manifest job of the install module's release, which runs the renderer of the release tag.

## Goals / Non-Goals

**Goals:**

- The controller renders on core 1.2.0 with catalog 4.9.0, and gives the same objects as before the move.
- Every fixture, the install module and the tests are on core 1.
- No pin is edited by hand: the `cue` module commands and the repo's tasks move every pin.
- The cascade task works again after the hold ends.
- An operator has one note that says what to change.

**Non-Goals:**

- A plain refusal for a catalog or a module on another core major. It is a change of its own in library.
- The pull requests after this change: the controller image in the install module, the release of the install module, the move of the cli and the cli pin.
- A change of the shared fixture script, of a workflow that renders the install module, or of the release workflow.
- The test module of the install module's release gate.

## Research & Decisions

The decisions stand in `decisions.md`. This section holds what the research found. It comes from one trial move, `evidence/01-controller-on-core-v1/README.md`, and from a second step on the same trial after the repo gained its own renderer of the install manifest, `evidence/02-renderer-on-core-v1/README.md`.

### The kernel on core 1 with today's fixtures

**Context**: Nobody had run the controller with a kernel on core 1.
**Explored**: The controller's test suites against the built branch of library's move, with the fixtures and the install module as published today.
**Finding**: The Go code builds with no change. A module that holds only core 2 fails when the kernel makes its instance: `cannot find module providing package opmodel.dev/core@v1`. A platform does not build with a catalog that is built on an old core 2 release: `#catalog.provides: field not allowed`. So 33 specs of the install module's suite, 16 specs of the registry-backed suite and three render tests fail, and every fixture must move.

### How the pins move

**Context**: The workspace rule forbids a hand edit of a pin, and the cascade task stops on a module file with no dependency under its core key.
**Explored**: The crossing with `cue mod get` and `cue mod tidy` in each module directory, then the cascade task with the planned edit and with the hold removed.
**Finding**: All eight fixtures and the install module cross with the two commands, and `cue vet` passes in each. The cascade task then exits 0 with no warning: it advances the fixture versions with the pinned cli, moves the consumers as text, and moves the catalog in the sample Platform and in `CatalogVersion()` to 4.9.0. A second run finds nothing, and so does the task of the install module. The four modulepackages keep their core 2 block until `cue mod tidy` runs in them, which needs the new fixture versions in a registry: the seeded local registry. The plan did not run that step.

### What the released cli can do with a module on core 1

**Context**: The fixtures and the install module are published and rendered by a cli whose kernel is on core 2.
**Explored**: `opm module version set`, `opm module publish --dry-run`, `opm catalog publish --dry-run` and `opm module build` of cli `v1.0.0-beta.14` on the moved fixtures and on the moved install module.
**Finding**: Versioning and the publish gates work for all of them. `opm module build` fails on a module that holds only core 1. So the fixtures can move now. No step of this repo builds the install module with the cli any more, so nothing in this repo waits for a cli on core 1.

### The install module and the kernel of the tree

**Context**: The design of the stage moved the install module in a pull request of its own.
**Explored**: The install module's suite with the kernel on core 1, with the module on core 2 and on core 1.
**Finding**: The suite renders the module from the tree with the controller's kernel, on a platform at the module's own catalog pin. It fails with the module on core 2 and passes with the module on core 1. No state of the module renders under both kernels, so the module moves in the same commit as the kernel.

### The renderer of the install manifest on core 1

**Context**: The first plan left one check red and one release a draft, because both rendered the install module with the pinned cli. The repo now renders the manifest with its own renderer.
**Explored**: The renderer of `main` in the trial copy, with the kernel on core 1: on the moved install module, on the install module of `main`, and through the suite of the install module.
**Finding**: The renderer writes 22 objects with the sha256 `7bc95d6d4657d5beb2957c8f45d5e1636b1c4cce606b88be2514c46c8363a12d`, the sha256 of the manifest that the released cli and the renderer on core 2 write for the module of `main`. A kernel on core 1 does not render the install module on core 2. The suite of the install module passes with 55 of 55 specs, the four specs of the renderer among them. So the check is green on this change, it would be red on a pull request that moves only the kernel or only the module, and the release of the install module needs no cli on core 1.

### The same objects before and after

**Context**: The move must not change what a cluster receives.
**Explored**: A render of the install module and of four fixture modules from their directories, with the controller of `main` and with the moved scratch copy.
**Finding**: 29 objects in five modules, among them Deployments, a StatefulSet, Services, a PersistentVolumeClaim, the CRDs and the RBAC objects. Each module gives one sha256, equal before and after.

### The tests that need something older

**Context**: Four specs take catalog `4.0.0` as a build older than the fixtures', and one spec takes the backup catalog fixture as a catalog from before core's provider set.
**Explored**: The specs with the kernel on core 1, and what is published on core 1.
**Finding**: Catalog 4.9.0 is the only catalog release on core 1, and core major 1 has no release before 1.2.0 that builds a catalog. Two dev builds of the catalog are on core 1 and sort before 4.9.0 (`evidence/02-renderer-on-core-v1/README.md`); no rule says that a dev build stays in the registry, and the skew specs were not run with one. A test with a made error value already proves how a skew error becomes a status (`internal/reconcile/resolution_test.go`).

## Decisions

The decisions of this change stand in `decisions.md`.

## The form in files

### Reconcile phases

- **Source**: no change.
- **Render**: the Platform reconciler generates the platform module on `opmodel.dev/core@v1`, and the renderers make each instance on core major 1. The rendered objects are equal to those before the move.
- **Apply**, **Prune**: no change.
- **Status**: no new condition and no new reason. A Platform with a catalog on core 2 reports the existing `BuildFailed`, and a module with no core major 1 reports the existing `RenderFailed`, each with CUE's text.

The sample Platform after the move, which the cluster tests apply:

```yaml
apiVersion: opmodel.dev/v1alpha1
kind: Platform
metadata:
  name: cluster
spec:
  registry:
    opmodel.dev/catalogs/opm@v4:
      version: "4.9.0"
```

### The cascade files

The build applies `evidence/01-controller-on-core-v1/cascade/cascade-files.patch` byte for byte. Its results are the `*.planned` files in the same folder. The edit changes the core key from `opmodel.dev/core@v2` to `opmodel.dev/core@v1` and nothing else: one line in `cascade.sh`, two texts in `pins.sh`, two texts in `module-pins.sh`, one line in `test.sh`, and the core rows of the suite's two data files, whose older core becomes `v1.1.0`.

| File | sha256 after the change |
| --- | --- |
| `.tasks/cascade/cascade.sh` | `6ca180637889ce40d88b828da6209513274b8daace8851cb22f302f39729e750` |
| `.tasks/cascade/pins.sh` | `02c0bc4074e6de60b66888219c1f4cf3b128e6810176a2bf9d309409ea3cda51` |
| `.tasks/cascade/module-pins.sh` | `c6825b90cd050eac214c436c209482b0fba23e1747697deaa39c39b193f11097` |
| `.tasks/cascade/lib.sh` | `d72bca993a94d836cb91959b869fdeba5a0d9043a1263af0ecef7135d0f3b7aa` (no change) |
| `.tasks/cascade/classes` | `46419df9ba39b70d869e4be0dfc5fb539d6f874fa633df0a23c3923942eeb073` (no change) |
| `.tasks/cascade/module-classes` | `6b8453882848a2893667de16bdf224ad4e9ea85ff6cb7bba8012d8367490b8d2` (no change) |

The org workflow repo records `pins.sh`, `lib.sh`, `classes` and `cascade.sh`.

### The order of the pin moves

1. The Go dependency: `go get github.com/open-platform-model/library@<the version that the parent session names>`, then `go mod tidy`.
2. The cascade files change as above.
3. The import text `opmodel.dev/core@v2` becomes `opmodel.dev/core@v1` in every CUE source file under `test/fixtures`, in `modules/opm_controller/module.cue`, and in the Go text that builds a module.
4. In `test/fixtures/catalogs/backup`, in each of the six folders under `test/fixtures/modules` and in `modules/opm_controller`: `cue mod get opmodel.dev/core@v1.2.0 opmodel.dev/catalogs/opm@v4.9.0`, then `cue mod tidy`. In `test/fixtures/catalogs/provider`, which pins no opm catalog: `cue mod get opmodel.dev/core@v1.2.0`, then `cue mod tidy`.
5. `.cascade-hold` goes, and `.cascade-frozen` gets the content of `evidence/01-controller-on-core-v1/cascade/cascade-frozen.planned`.
6. `CASCADE_ALLOW_DIRTY=1 task -x deps:cascade` runs once. `CASCADE_RESOLVER` MUST name the resolver of the org workflow repo at a commit that accepts core at major 1, taken from `origin/main` of that repo into a scratch folder. The task advances the six fixture modules and the provider catalog by one patch version with the pinned cli, moves the fixture version in each consumer, and moves the catalog in the sample Platform and in `CatalogVersion()` to `4.9.0`.
7. The backup catalog fixture, which the task leaves alone by design: `opm catalog version set 0.1.1 test/fixtures/catalogs/backup` with the pinned cli, and the `version` of the claim in `test/fixtures/modules/backup_provider/components.cue` follows.
8. The modulepackages: the local registry starts, `task examples:seed` seeds it from the tree, and `task examples:consumers FIX=1` with `CONSUMERS_CUE_REGISTRY` on the mixed mapping writes the module file that `cue` resolves for each of the four. The core 2 block goes there.

The cascade task MUST NOT run before the fourth point: it stops on a module file with no dependency under its key. The install module crosses with the `cue` module commands this one time; `task -x deps:cascade:module` finds nothing to move after it.

### The tests

| Tests | What they protect | What they become |
| --- | --- | --- |
| Three tests in `internal/render/required_values_test.go` | The kernel's own failure for unset values, each value named | Kept; the module text imports `opmodel.dev/core@v1` |
| The made core literals in `internal/render/warnings_test.go`, `internal/reconcile/warnings_test.go` and the three `transformerregistration_*_test.go` files | Build compatibility, contracts and warnings on made values | Kept; the literals name `opmodel.dev/core@v1` with made versions on major 1 |
| The three skew specs in `test/integration/reconcile/skew_test.go` | The typed skew refusal, the `SkewRefused` status and the warning event, through a real render | Kept; the older build is `4.9.0`; while the fixtures pin `4.9.0` they skip with that reason, also under the force flag |
| The generation-defect spec in `internal/controller/platform_controller_test.go` | A generation defect names the registry entry | Kept; its older build is `4.9.0`, with the same skip |
| "accepts a claim on a catalog built against a core older than the provides field" in `backup_fixture_test.go` | Acceptance through the deprecated fold | Removed with its requirements: no catalog on core major 1 pins an older core |
| "accepts a claim on a catalog built against a core with the provides field" | Acceptance through the field | Kept; the core path of the test is `opmodel.dev/core@v1` |
| The other backup specs, the example module specs, the renderer specs | The render of the fixtures | Kept; they pass on the moved fixtures |
| `test/integration/controllermodule` | The install module against the kustomize install, Pod Security, its values, and the renderer of the install manifest against the suite's own render | Kept with no change |
| `hack/controller-module/manifest` | The form of the written manifest and the shape of the two workflows that run the renderer | Kept with no change |
| `.tasks/cascade/test.sh` and its data | The cascade task and the pin reports | The core key and the older core are on major 1 |

### The frozen-pins file

`.cascade-frozen` keeps the entries of `skew_test.go` and `platform_controller_test.go`, with catalog `4.9.0` in their reasons. It gains one entry: `hack/testdata/controller-module-release-check/module/cue.mod/module.cue`, with the keys `opmodel.dev/catalogs/opm@v4` and `opmodel.dev/core@v2`. That module file is offline data of the release gate: nothing imports its deps, `cue mod tidy` would delete them, and the cases of the gate's test edit its versions as text. It is the one tracked module file that names core 2 after the change.

### The breaking note

The title of the pull request: `feat!: build the controller on core 1.2.0`. The footer block for the notes of the pull request body, which the merge passes as the squash message:

```text
BREAKING CHANGE: the controller builds on opmodel.dev/core at major 1, through the library release whose kernel is on core 1.2.0. It resolves opmodel.dev/core at major 1 at startup, and each platform that it generates and each instance that it makes is on core major 1. Core 1.2.0 holds the same schema as core 2.0.0-beta.4, and the rendered objects are equal. No CRD, no flag and no value of the install module changes. To migrate: first, before the upgrade, move the cluster Platform to a catalog that is built on core 1, opmodel.dev/catalogs/opm at 4.9.0 or later; with an older catalog the Platform reports BuildFailed, or each workload render fails with "output is not concrete". Second, run only modules that hold opmodel.dev/core at major 1 in their dependency list, through their own imports or through a catalog on core 1; without it a render fails with "cannot find module providing package". Third, a registry mirror must hold opmodel.dev/core at v1.2.0, which the controller resolves at startup. Fourth, the install module opmodel.dev/modules/opm_controller pins core 1.2.0 and catalog 4.9.0 from its next release; take it only with a tool whose kernel is on core 1.
```

No line of the block starts with a word and an opening parenthesis, and it holds no `@`.

### The partner change in the org workflow repo

It merges before this change. It touches `wiring/lib.sh`, so the pin rule of that repo asks for a trial repo: this repo, whose first live runs are watched. Its content:

- **The copy of the pin reader** (`pins_opm_controller` in `.github/scripts/cascade/wiring/lib.sh`). Two texts change from `opmodel.dev/core@v2` to `opmodel.dev/core@v1`: the key that the copy searches in `test/fixtures/modules/hello/cue.mod/module.cue`, and the key of the row that it prints. After the move the copy prints `opmodel.dev/core@v1`, `core`, `test`, `v1.2.0` and no label, as `.tasks/cascade/pins.sh` does. The other three rows stay.
- **The rows of the table** (`mirror_sources`, receiver `opm-controller`): `.tasks/cascade/pins.sh` takes `02c0bc4074e6de60b66888219c1f4cf3b128e6810176a2bf9d309409ea3cda51`, and `.tasks/cascade/cascade.sh` takes `6ca180637889ce40d88b828da6209513274b8daace8851cb22f302f39729e750`. The rows of `lib.sh` and `classes` stay.
- **The allow-list and the classes** stay: the task writes the same paths. The comment that names the commit of this repo from which the allow-list was read names the file after the move.
- **The mirror case**, as for the catalog: byte copies of the four recorded files under `wiring/test/receivers/opm-controller/` (`pins.sh.copy`, `lib.sh.copy`, `classes.copy`, `cascade.sh.copy`). `pins.sh.copy` and `cascade.sh.copy` are the planned files of this change; the other two are the files of `main` today. The case proves each recorded sha256 against its copy, and runs this repo's reader beside the mirror on the same commits. The reader sources `lib.sh` from its own folder, so the case lays the copies side by side under their real names.
- The copy of the install module's pin report is not in the org workflow repo, so `module-pins.sh` needs no row.

The build holds the two files to the planned bytes with a sha256 check. When a review changes them, the rows of the partner change follow before either merges.

### The order across the controller, its install module and the cli

1. The partner change merges in the org workflow repo.
2. Library releases its kernel on core 1.
3. This change merges: the controller, the fixtures and the files of the install module, in one squash commit. The fixtures reach GHCR on the merge.
4. The controller's release pull request merges, and the controller releases as 1.0.0-beta.11. The bot opens the image pull request of the install module, which merges.
5. The install module's release pull request merges, when its release gate passes and its identity commit is there. It MUST NOT merge before the image pull request: a module on core 1 that installs a controller on core 2 keeps the fault that the move ends. The publish step puts install module 0.2.0 into the registry, and the manifest job renders it with the renderer of the release tag, whose kernel is on core 1. The release is complete.
6. The cli moves to core 1, pins that install module and that controller, and releases.

Every `main` stays green in this order, no check is red, and no release stays a draft. The cli pin of this repo (`.opm-cli-version`) still names a cli on core 2 until the bot moves it after the sixth point. That cli sets versions and publishes the fixtures and the install module, which it can do across the core major; it renders nothing in this repo.

The install module's open release pull request proposes a patch release today. When it merges before this change, that release is made on core 2 with the kernel of its tag, and the release after this change is still 0.2.0.

## Risks / Trade-offs

- An operator who upgrades with an old Platform gets CUE's error, which does not name the cause. The breaking note says it; a plain refusal is library's follow-up.
- One squash commit releases both units, against the repo's rule for the install module. The rule has one forced exception already, for a change of the CRDs or the RBAC; this is a second one, for a move across a core major.
- The publish of the install module on core 1 by the pinned cli ran only as a dry run, and the manifest job of the release renders from the registry for the first time at that release. Each is watched at the first release after the move.
- Four registry-backed specs skip until a catalog after 4.9.0 is pinned.
- The first slice is large: the kernel, about 50 fixture files and the tests are true only together.
- The record covers five modules. A transformer that none of them uses could render differently, and the record would not show it.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| Kernel on core 1 | The reconcilers and the renderers, in the repo's Go suites (`task dev:test`) | A render that fails or changes shape on core 1, a generated platform that is not on core 1, a startup that does not resolve the schema, a wrong acceptance of the backup claim | The equality with the render before the move; a run in a cluster, which the cluster tests of the pull request make; the skew refusal through a real render, until a later catalog is pinned | Core and the opm catalog: the real registry. The fixtures: the seeded local registry. The API server: envtest |
| Fixtures on core 1 | The fixture script with the pinned cli: `task examples:check`, `task examples:seed` and `task examples:consumers` | A fixture that the released cli refuses to publish, a changed fixture with no new version, a consumer that pins something else than `cue` resolves | The publish to GHCR, which runs on the merge | The pinned cli: the real release. Core and the opm catalog: the real registry. The fixtures: the seeded local registry |
| Install module on core 1 | The suite `test/integration/controllermodule`, which renders the module with the controller's kernel and through the renderer of the install manifest, and the offline tests of the module's release gate | A module that does not render under the kernel of the tree, a render that differs from the kustomize install, a manifest of the renderer that differs from the suite's render, a pod that Pod Security refuses, a wrong value check | The apply of the manifest to a cluster, which the check "Install manifest on a fresh cluster" makes on the pull request; the render of the published module from the registry and the release itself, which first run at the release of the install module; the render by a cli on core 1, which the cli's own move proves | Core and the opm catalog: the real registry. The API server: envtest |
| Cascade task and pin reports | The commands `task -x deps:cascade` and `task -x deps:cascade:module` and the scripts `.tasks/cascade/pins.sh` and `.tasks/cascade/module-pins.sh`, run by the suite `task -x deps:cascade:test` | A wrong core key, a pin report under the old key, a hold that stays, a pinned commit of the org workflow repo that does not record the tree's files | A live run of the bot; the check of the org workflow repo, which runs there | The resolver: the suite's stub in the offline set. The real registry and GitHub: the full set |
| Record of the move | Not proven by a test | Nothing after the move: the comparison is made on the trial and again on the built branch, and kept in the change | A lasting test would hold files that change with every catalog release; the suite of the install module and the specs of the example modules hold the shape of the render. A transformer that none of the five modules uses is not compared | Core and the opm catalog: the real registry, at both pairs of versions |
| Docs | Not proven by a test | A broken docs build (`task docs:bundle:check`) | The words of the docs: verify reads the docs list. No doc of the site names a core version | None |

## Interface sheet

Settled at Program design.

### Kernel on core 1

- Names: the controller binary with its flags as they are, the `Platform`, `ModuleInstance` and `ModulePackage` resources, the conditions `Ready` with the reasons `Generated`, `BuildFailed`, `RenderFailed` and `SkewRefused`.
- A caller must know: the controller resolves `opmodel.dev/core@v1` at startup and stops when the registry does not hold it. A Platform must name a catalog that is built on core 1. With a catalog on an old core 2 release the Platform reports `Ready=False` with reason `BuildFailed`; with a catalog on core 2 at the same schema a workload render fails with `output is not concrete`. A module with no `opmodel.dev/core@v1` in its dependency list fails with `RenderFailed` and the text `cannot find module providing package opmodel.dev/core@v1`. The rendered objects of a module on core 1 equal those before the move.
- Hidden: which library release carries the kernel, and how the platform module is generated.

### Fixtures on core 1

- Commands: `task examples:check` (the publish gates as a dry run, and "changed implies bumped" against `BASE_REF`), `task examples:seed` (publishes the tree's fixtures into the local registry that `CUE_REGISTRY` maps `testing.opmodel.dev` to; it refuses a GHCR mapping), `task examples:consumers` (checks each modulepackage against what `cue` resolves; `FIX=1` writes the resolved file; `CONSUMERS_CUE_REGISTRY` names the mapping).
- A caller must know: each fixture module and each fixture catalog imports `opmodel.dev/core@v1` and pins core `v1.2.0`; each fixture that pins the opm catalog pins `v4.9.0`. Each carries one version that is new in the change. `fixtures.CatalogVersion()` returns `4.9.0`. A check exits 0 when it passes and 1 with the name of the fixture when it does not.
- Hidden: the script `hack/fixtures.sh`, which is shared with the cli and does not change.

### Install module on core 1

- Names: the module `opmodel.dev/modules/opm_controller@v0`, its `#config` values, the suite `test/integration/controllermodule`.
- Commands: `task controller-module:manifest`, which writes the install manifest of the module directory to standard output with the kernel that `go.mod` pins.
- A caller must know: the module imports `opmodel.dev/core@v1` and pins core `v1.2.0` and catalog `v4.9.0`. Its values and its rendered objects do not change, and the install manifest keeps its bytes. A tool renders it only with a kernel on core 1; a tool on core 2 fails with `import failed` at the instance that it makes, and so does a kernel on core 1 with the module on core 2.
- Hidden: the generated CRD and RBAC files, and the release files of the module.

### Cascade task and pin reports

- Commands: `task -x deps:cascade` and `task -x deps:cascade:module`. They read `CASCADE_RESOLVER` (the absolute path of the resolver), `CASCADE_ALLOW_DIRTY` (`1` lets a run start on a tree with changes) and `CASCADE_BASE` (the base of the version advance, default `origin/main`).
- Exit codes: 0, the working tree changed; 3, nothing to do. Any other exit code is an error, as before.
- A caller must know: the core key is `opmodel.dev/core@v1` in both scopes. A module file with no dependency under that key stops the task with the name of the file and the key.
- Pin reports: `.tasks/cascade/pins.sh WORKTREE` or `.tasks/cascade/pins.sh <ref>` prints one row for each pin: key, display name, class, version, labels. The core row is `opmodel.dev/core@v1`, `core`, `test`, read from `test/fixtures/modules/hello/cue.mod/module.cue`. `.tasks/cascade/module-pins.sh` prints the install module's catalog row and its core row, keyed `opmodel.dev/core@v1`, both `shipped`.
- Suite: `task -x deps:cascade:test`; `CASCADE_TEST_SET=offline` runs the set with no network.
- Hidden: the shell functions of `lib.sh` and `cascade.sh`.

## Libraries

Settled at Program design.

- Go module `github.com/open-platform-model/library`, the version that the parent session names (was `v1.0.0-beta.10`), known. Not checked: it is OPM's own module.
- Go module `golang.org/x/mod`, version `v0.42.0` (was `v0.41.0`), known. Not checked: the library release requires it, and Go takes the highest version that a module requires.
- CUE module `opmodel.dev/core`, version `v1.2.0` (was `v2.0.0-beta.4`), known. Not checked: it is OPM's own module, from OPM's own registry.
- CUE module `opmodel.dev/catalogs/opm`, version `v4.9.0` (was `v4.8.0`), known. Not checked: it is OPM's own module, from OPM's own registry.

## Docs

Settled at Slices and tests.

### New

none

### Changed

- The backup catalog fixture and its test, in `test/fixtures/modules/README.md`: the fixture pins core `v1.2.0`, and one acceptance spec is left. Search for `v2.0.0-beta.1`, `v2.0.0-beta.3` and `fold`.
- The core path in the comment of `.tasks/module.yaml` and in the comments and skip messages of the tests. Search for `opmodel.dev/core@v2`.
- The rule that a pull request that changes the install module changes nothing else, and that its pins move only through its own task, in `references/release-units.md` and `AGENTS.md`: a move of the kernel across a core major moves the module's pins in the same pull request, with the `cue` module commands. Search for `changes nothing else` and `only through`.
- How the commit of the org workflow repo moves, in `references/release-cascade.md`: also with a change of a recorded cascade file. Search for `pin the cascade`.
- How the skew specs and the generation-defect spec choose their older build and when they skip, in `references/fixtures.md` and `references/testing-and-lint.md`. Search for `skew` and `OPM_TEST_REGISTRY_FORCE`.

### Retired

- `opmodel.dev/core@v2` as the core of the fixtures and of the install module. The sentence on the beta line in `CONSTITUTION.md`, `openspec/config.yaml` and `references/release-units.md` keeps it: that line is still a prerelease line.
- Catalog `4.0.0` as the older build of the skew tests.

### Removed

- The part of `test/fixtures/modules/README.md` on the old core pin of the backup catalog and on the spec that accepts a claim through the fold.

## Slices

### S1: The controller builds on core 1

Delivers: Registry sourced from existing flag; The default schema is on core major 1; Schema resolves successfully; Schema unreachable fails fast; The record shows equal bytes on the built branch; Core pin follows the library; Fleet renders on core major 1; No fixture pins core 2; Metadata derives from identity; A claim on a catalog built against a newer core is accepted through the decoded field; The spec fails when its premise breaks; Catalog and core move as a consistent set; Core already ahead of the catalog's core; Newer core published but not pinned by the catalog; Core hold holds the catalog; Module pins move, image and version stay; Catalog hold holds the module; Pin report keys are unique; The pin reports name core at major 1; The tasks find nothing to move after the crossing; The one module file on core 2 is frozen; A spec that waits for an older build skips under the force flag
Seam: Kernel on core 1; Fixtures on core 1; Install module on core 1; Cascade task and pin reports; Record of the move; Docs
May affect: internal/render/required_values_test.go; internal/render/warnings_test.go; internal/reconcile/warnings_test.go; internal/controller/transformerregistration_buildcompat_test.go; internal/controller/transformerregistration_catalog_test.go; internal/controller/transformerregistration_contracts_test.go; internal/controller/platform_controller_test.go; test/integration/reconcile/backup_fixture_test.go; test/integration/reconcile/skew_test.go; test/integration/reconcile/platform_recovery_test.go; .tasks/cascade/test.sh
Depends on: none
Done when: `task dev:fmt dev:vet dev:lint` pass, the Go suites pass against the seeded local registry with `OPM_TEST_REGISTRY_FORCE=1`, `task examples:check` and `task examples:consumers` pass, `CASCADE_TEST_SET=offline task -x deps:cascade:test` passes, the three changed cascade scripts have the sha256 of this design, the install manifest of the built branch has the sha256 of the install manifest of `main`, and the only tracked `cue.mod/module.cue` that names `opmodel.dev/core@v2` is the one that `.cascade-frozen` lists.
Evidence: `evidence/01-controller-on-core-v1/README.md` (what fails with the kernel on core 1, the crossing with the `cue` module commands, the gates of the released cli, the install module's suite, the equal bytes, the cascade task after the crossing, the tests that need something older); `evidence/01-controller-on-core-v1/cascade/cascade-files.patch` (the planned bytes of the cascade files); `evidence/01-controller-on-core-v1/cascade/cascade-frozen.planned` (the planned frozen-pins file); `evidence/02-renderer-on-core-v1/README.md` (the renderer of the install manifest with the kernel on core 1, and the dev builds of the catalog on core 1)

### S2: The pin of the org workflows

Delivers: One reference moves alone; The module's resolver checkout follows the pin; The pinned commit records the tree's cascade files
Seam: Cascade task and pin reports
May affect: .tasks/cascade/test.sh
Depends on: S1
Done when: all seven references to the org workflow repo name the commit that the parent session named, `task cascade:wiring:check` and `task deps:release-check` pass, and the full set of `task -x deps:cascade:test` passes with the new case.
Evidence: `evidence/01-controller-on-core-v1/README.md` (the checksums of the planned cascade files, and the resolver of the org workflow repo's `main` with the new core key)
