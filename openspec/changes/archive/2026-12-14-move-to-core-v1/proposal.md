# Proposal

## Why

The tools release 1.0.0 on core 1.2.0, because a stable release cannot build on a beta. The controller still renders with a kernel on `opmodel.dev/core@v2.0.0-beta.4`. Catalog 4.9.0, the first catalog on core 1, is released, and a fresh install with a released cli writes it into the cluster Platform beside a controller on core 2: workloads then fail to render. A kernel on one core major does not render with a catalog on the other, so the controller takes the library release on core 1, catalog 4.9.0 and the end of its hold of the catalog pin in one change (tracker: open-platform-model/.github issue 38).

## What Changes

- **BREAKING**: the controller builds on the library release whose kernel is on core 1.2.0. It resolves `opmodel.dev/core@v1` at startup, and each platform that it generates and each instance that it makes is on core major 1. A Platform must name a catalog that is built on core 1 (`opmodel.dev/catalogs/opm` at 4.9.0 or later), and each module must hold core major 1 in its dependency list.
- **BREAKING**: the install module `opmodel.dev/modules/opm_controller` pins core `v1.2.0` and catalog `v4.9.0`. A tool that renders it needs a kernel on core 1.
- Every fixture moves to core 1 and catalog 4.9.0: six fixture modules, two fixture catalogs and four modulepackages, each with one new version. The `cue` module commands and the repo's own tasks move every pin; none is edited by hand.
- The repo's cascade task and its two pin reports read core under the key `opmodel.dev/core@v1`. The hold of the catalog pin at 4.8.0 (`.cascade-hold`) ends.
- The tests that need a catalog build older than the fixtures' (three skew specs and the generation-defect spec) name catalog 4.9.0 and skip with that reason while the fixtures pin 4.9.0. They run again when the fixtures pin a later catalog. The acceptance spec of a catalog from before core's provider set goes, with its requirements: core major 1 has no release before 1.2.0 that builds a catalog.
- One module file stays on core 2 as text: the test module of the install module's release gate. Nothing resolves its pins.
- The last slice pins the commit of the org workflow repo that records the new cascade files.

## User stories

- As a cluster operator, I want a controller that renders with the catalog that a fresh install writes, so that my workloads render again.
- As a cluster operator, I want one note that says what I must change before I upgrade, so that I upgrade in one step.
- As a maintainer of the cli, I want an install module on core 1 in the registry, so that the cli can move to core 1.
- As a maintainer of this repo, I want the cascade task on the new core key, so that the bot moves the pins again after the hold ends.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `library-kernel-runtime`: the default schema is `opmodel.dev/core@v1`; the render on core 1 was compared with the render before the move (added).
- `platform-module-generation`: the generated module file pins `opmodel.dev/core@v1`.
- `example-test-modules`: the fleet renders on core major 1; the requirement that held the backup catalog on an older core goes.
- `registration-acceptance`: the five requirements on the two paths of the provider set go, and two requirements on the provider set that core computes take their place.
- `deps-cascade`: the core key is `opmodel.dev/core@v1` in both scopes and in both pin reports; a move across a core major is made with the `cue` module commands (added).
- `cascade-receiver`: the commit of the org workflow repo may move in the pull request that changes a recorded cascade file, and the full cascade suite compares the recorded checksums with the tree.
- `test-registry-lifecycle`: a spec that waits for an older published build skips with its reason, also under the force flag (added).

## Impact

**SemVer: MAJOR after GA; on the beta line it ships as the next beta.** The title is `feat!: build the controller on core 1.2.0`. The controller releases as 1.0.0-beta.11 through its open release pull request. The install module releases as 0.2.0 through its own open release pull request, because a break raises the minor of a 0.x module. This change edits no file of either pull request.

**API types and reconcilers:** no CRD, no flag and no value of the install module changes. No Go file outside the tests changes: the core major of the kernel comes from library. The Platform reconciler generates the platform module on core 1, and the ModuleInstance and ModulePackage reconcilers render on it.

**What a consumer must change (the note of the pull request body):**

1. Before the upgrade, move the cluster Platform to a catalog that is built on core 1: `opmodel.dev/catalogs/opm` at 4.9.0 or later. With an older catalog the Platform reports `BuildFailed`, or each workload render fails with `output is not concrete`.
2. Run only modules that hold `opmodel.dev/core` at major 1 in their dependency list, through their own imports or through a catalog on core 1. Without it a render fails with `cannot find module providing package opmodel.dev/core@v1`.
3. A registry mirror must hold `opmodel.dev/core` at major 1, at `v1.2.0`. The controller resolves it at startup and stops when it cannot.
4. Take install module 0.2.0 or later only with a tool whose kernel is on core 1.

**Other repos, in order:**

1. The partner change in the org workflow repo merges (its content is in `design.md`).
2. Library releases its kernel on core 1.
3. This change merges. It holds the controller and the files of the install module.
4. The controller releases. The bot then opens the image pull request of the install module, which merges.
5. The install module releases, complete with its install manifest. Its publish step puts the module on core 1 into the registry, and its manifest step renders it with the kernel of the release tag, which is on core 1.
6. The cli moves to core 1 with that install module, and releases.

Everything after this change is a later pull request and is not planned here.

**No red check on this pull request:** the repo renders the install manifest with a renderer of its own, on the kernel that `go.mod` pins. The check "Install manifest on a fresh cluster" starts on this pull request, because it changes `go.mod` and the install module. A trial rendered the moved install module with the kernel on core 1 to the same bytes as the released manifest (`evidence/02-renderer-on-core-v1/README.md`), so the check applies the file that it applies on `main` today.

**Open pull requests:** the two release pull requests stay as they are. The release bot rebuilds them after the merge.

**Complexity (Principle VII):** none added. The cascade files change one key. No new code path.

## Enhancement

None.
