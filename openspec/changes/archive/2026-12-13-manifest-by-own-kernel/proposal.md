# Proposal

## Why

Two steps of this repo render the controller module's install manifest with the pinned opm CLI: the pull request job "Install manifest on a fresh cluster" and the manifest job of the module's release. A CLI can only render a module whose core major is the one of its own kernel. The CLI in turn needs the controller module in the registry, because its required cluster test installs the controller from it. So when the kernel moves to another core major, each side waits for the other: the module's release cannot render its manifest until a CLI on the new major exists, and that CLI cannot pass its test until the module on the new major is released.

The controller already holds a kernel, and its integration suite already renders the controller module with it. When the repo renders the install manifest with that kernel, the kernel and the module always come from one tree, and the cycle is gone: for the move to core 1 now, and for every later core major.

The change lands before the controller moves to core 1.2.0, while the released CLI still renders the module. That is the one moment at which the new render can be proven against the old one byte for byte.

Tracker: open-platform-model/.github#38.

## What Changes

- A small Go package and command under `hack/controller-module/manifest` render the controller module with the kernel that the tree's Go module files pin, and write the manifest. It renders a module directory, or a published version from the registry.
- The command writes the same bytes as `opm module build` wrote: the same objects, the same order, the same YAML form and the same `app.kubernetes.io/managed-by: opm-cli` label. The repo now owns that order and that form, about thirty lines of presentation code. The library has no public writer of a manifest file.
- `controller-module.yml` and the `module-manifest` job of `release.yml` call the command with `go run`. Neither installs the opm CLI any longer. The order check and the image check stay as they are.
- The pull request job starts on a change of `go.mod` or `go.sum`, which now pin the kernel that renders. It no longer starts on a change of `.opm-cli-version`.
- In a recovery run of the release, the renderer is the one of the tag's tree, as the release gate and the opm CLI are.
- A task, `controller-module:manifest`, runs the command for people.
- `go.yaml.in/yaml/v3` becomes a direct dependency at the version the repo already has (`v3.0.5`). No version changes.

What stays: `.opm-cli-version` and every other step that installs the CLI it names. Those are the version step of the module's release pull request, the module's publish, the fixture publishes and their gates, the test workflows and the cascade task. The published module, its version train and the release assets do not change.

No release: the pull request title is `ci(controller-module): ...`, which release-please hides in both packages. After GA the class would be the same: tooling ships nothing.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `controller-module-release`: the install manifest is rendered with the kernel of the checked-out tree and by no opm CLI; it keeps one order, one form and its managed-by label; the pull request job follows the Go module files; a recovery run keeps the tag's renderer.

## Impact

- New: `hack/controller-module/manifest/` (a Go package, its command and its tests), a spec in `test/integration/controllermodule/`, the task `controller-module:manifest`.
- Changed: `.github/workflows/controller-module.yml`, `.github/workflows/release.yml` (the `module-manifest` job only), `go.mod`, the comment of `hack/controller-module/defaults.cue`, `AGENTS.md` and `references/release-units.md`.
- Not changed: `modules/opm_controller/`, the controller's code, its image, its CRDs, `.opm-cli-version`.
- The pending release pull requests of the controller and of the controller module gain no line. A module release that is cut after this change renders its manifest with the tag's kernel.
- The plan that moves the controller to core 1.2.0 gets simpler. Its pull request job renders the module on core 1 with the kernel of its own tree, so that check is green. The module's first release on core 1 attaches its manifest in its own run and does not stay a draft, so no recovery run and no workflow fix after the CLI's release are needed.

## Enhancement

None.
