# The renderer of the install manifest on core 1

A side step of the refine of the plan, made on 2026-12-14. After the first plan was written, `main` gained a renderer of its own for the install manifest (`hack/controller-module/manifest`, squash commit `377f3a22`). It renders with the kernel that `go.mod` pins, and no opm cli renders the manifest any more: not the check "Install manifest on a fresh cluster", and not the manifest job of the install module's release. This step settles what that renderer does at the move.

## Setup

- The scratch copy of the first trial (`evidence/01-controller-on-core-v1/README.md`): `opm-controller` at `50d571c7`, every fixture and the install module crossed to core `v1.2.0` and catalog `v4.9.0`, and a `replace` of `github.com/open-platform-model/library` to the built branch of library's move (local head `1e969e2d`), whose kernel is on core 1.2.0.
- Copied into it from `main` at `377f3a22`: the folder `hack/controller-module/manifest`, the file `hack/controller-module/defaults.cue` and the spec file `test/integration/controllermodule/manifest_test.go`. The workflow files of the copy stayed those of `50d571c7`.
- A second scratch copy at `f7d32cef`, with the install module as it is on `main` today (core `v2.0.0-beta.4`, catalog `v4.8.0`).
- `CUE_REGISTRY` set to `opmodel.dev=ghcr.io/open-platform-model,registry.cue.works`, read only. Nothing was published.

## 1. The renderer on core 1 gives the bytes of the released manifest

Command, in the moved copy: `go run ./hack/controller-module/manifest/cmd > install.yaml`.

- Exit 0, 22 objects.
- sha256 of the output: `7bc95d6d4657d5beb2957c8f45d5e1636b1c4cce606b88be2514c46c8363a12d`.

That is the sha256 that the change which added the renderer recorded for the render of the module directory on `main`, by the renderer on core 2 and by the released cli `v1.0.0-beta.14` alike (`openspec/changes/archive/2026-12-13-manifest-by-own-kernel/evidence/01-kernel-render-compare/sha256.txt`). So the move does not change one byte of the install manifest, and the check "Install manifest on a fresh cluster" applies the same file to its cluster as it does on `main` today.

## 2. The install module and the kernel still move together

Command, in the moved copy: `go run ./hack/controller-module/manifest/cmd --dir <the second copy>/modules/opm_controller`.

- Exit 1, no output: `manifest: synthesizing the instance: Kernel.SynthesizeInstance: instance synthesis: loading instance package ... (./opm-synth-instance): import failed`.

The reverse, on `main` at `377f3a22` (the kernel on core 2): `go run ./hack/controller-module/manifest/cmd --dir <the moved copy>/modules/opm_controller`.

- Exit 1, no output, with the same `import failed` error.
- The same command with no `--dir`, on the install module of `main`, exits 0 with the sha256 `7bc95d6d4657d5beb2957c8f45d5e1636b1c4cce606b88be2514c46c8363a12d`.

A kernel on core 1 does not render the install module on core 2, and a kernel on core 2 does not render the install module on core 1. The check starts on a change of `go.mod`, `go.sum` or `modules/opm_controller/**`, so a pull request that moves only the kernel, or only the module, is red in it. Both move in one pull request.

## 3. The suite of the install module, with the renderer's specs

Command, in the moved copy: `go test ./test/integration/controllermodule/ -count=1 -v`, with `OPM_TEST_REGISTRY_FORCE=1`, `KUBEBUILDER_ASSETS` as an absolute path and `KUSTOMIZE` on the repo's pinned binary.

- `Ran 55 of 55 Specs`, `55 Passed | 0 Failed | 0 Pending | 0 Skipped`. The four specs of "The install manifest renderer" are among them: the renderer gives, one for one, the objects of the suite's own render.

## 4. The renderer's own tests

Command, in the moved copy: `go test ./hack/controller-module/manifest/... -count=1`.

- The package `cmd` passes.
- The package `manifest` fails in one test only, `TestControllerModuleWorkflow_KernelPinStartsTheProof`. It reads the workflow files, and the copy holds those of `50d571c7`, from before the renderer. It says nothing about the move. The same tests pass on `main`.

## 5. Two dev builds of the catalog are on core 1 and older than 4.9.0

The first plan said that catalog 4.9.0 is the only catalog release on core 1. That holds for releases. The registry also holds dev builds, and two of them were built after the catalog moved to core 1 and before 4.9.0 was released.

Read from the module file that `cue mod get` downloads for each build:

| Catalog build | Published | Core pin |
| --- | --- | --- |
| `v4.8.0-0.dev.1797153507.g981eae4` | 2026-12-13 09:20 UTC | `opmodel.dev/core@v2` at `v2.0.0-beta.4` |
| `v4.8.0-0.dev.1797166409.g426c2a3` | 2026-12-13 12:54 UTC | `opmodel.dev/core@v1` at `v1.2.0` |
| `v4.8.0-0.dev.1797176080.gc69a261` | 2026-12-13 15:36 UTC | `opmodel.dev/core@v1` at `v1.2.0` |
| `v4.9.0` | 2026-12-13 15:41 UTC | `opmodel.dev/core@v1` at `v1.2.0` |

Both dev builds on core 1 sort before `4.9.0`. Of the newest 100 builds of the catalog in the registry, 92 are dev builds, and the oldest of them is from 2026-10-02, so no clean-up has removed a dev build in that time. No rule was found that says a dev build stays. The skew specs were not run with a dev build as their older build.

## Not measured

- The cluster half of the check: the apply of the manifest to a kind cluster and the rollout. It runs on the pull request. Its input has the bytes of today's green run.
- The manifest job of the release (`go run ./hack/controller-module/manifest/cmd --version <X.Y.Z>`, from the registry). It first runs at the next release of the install module.
- A real publish of the install module on core 1 by the pinned cli. Its dry run passed in the first trial.
