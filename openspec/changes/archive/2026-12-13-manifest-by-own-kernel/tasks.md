# Tasks

## 1. The renderer

- [x] 1.1 Tests of the writer, in `hack/controller-module/manifest/`: a fixed set of objects of several kinds, namespaces and names, given in a mixed order, gives the bytes of a golden file under `testdata/`. Covers the scenario "Fixed objects give fixed bytes".
- [x] 1.2 Test of the command, in `hack/controller-module/manifest/cmd/`: with a directory that holds no module, the entry function returns exit code 1, writes one message to its error stream and nothing to its output stream. Covers "Failed render writes nothing".
- [x] 1.3 Spec in `test/integration/controllermodule/`, with the registry rule of the suite (skip without a registry, fail under `OPM_TEST_REGISTRY_FORCE=1`): `manifest.Render` on the module directory gives, one for one, the objects of the suite's own render at empty values as `opm-controller` in `opm-system`, apart from the value of the managed-by label; every object carries `app.kubernetes.io/managed-by: opm-cli`; and on a scratch copy of the module with non-empty `debugValues` the objects are the same as without them. Covers "Render of a directory equals the kernel's render", "Managed-by label" and "Module debug values are not used".
- [x] 1.4 The package `hack/controller-module/manifest`: `Render` and `Write`, as the interface sheet of the design gives them. The steps around the kernel are the five of `evidence/01-kernel-render-compare/README.md`. Write the code from the spec and the sheet, not from the trial program.
- [x] 1.5 The command `hack/controller-module/manifest/cmd`: the options `--dir`, `--version` and `--values` with their defaults; it copies the manifest to standard output only when the whole render succeeded.
- [x] 1.6 `go mod tidy`: `go.yaml.in/yaml/v3 v3.0.5` moves to the direct block of `go.mod`. No version changes; stop and report when another line moves.
- [x] 1.7 The task `controller-module:manifest` in `.tasks/controller-module.yaml`, and its row in the task table of `AGENTS.md`.
- [x] 1.8 Run `task controller-module:manifest` into a file and run `hack/controller-module/manifest-order.sh` and `hack/controller-module/manifest-image.sh` on it. Both pass.
- [x] 1.9 Gates: `task dev:fmt dev:vet dev:lint dev:test` pass.

## 2. The workflows call the renderer

- [x] 2.1 A Go test in `hack/controller-module/manifest/` that reads `.github/workflows/controller-module.yml` and `.github/workflows/release.yml`: no workflow under `.github/workflows/` holds `opm module build`; both render steps run `go run ./hack/controller-module/manifest/cmd`; the render line of the release has no `${TOOLS}` prefix and passes `--version`; the paths of the pull request job hold `go.mod` and `go.sum` and do not hold `.opm-cli-version`. Covers "No render step runs the opm CLI", "Kernel pin starts the proof", "Renderer stays the tag's" and "Fixed script runs against the tag".
- [x] 2.2 `controller-module.yml`: the render step runs the command; the job no longer installs the opm CLI (kind stays); `CUE_REGISTRY` replaces `OPM_REGISTRY`; `KUBECONFIG: /nonexistent` goes; the paths gain `go.mod` and `go.sum` and lose `.opm-cli-version`; the header comment says who renders.
- [x] 2.3 `release.yml`, the `module-manifest` job only: the render step runs the command of the checked-out tag with `--version "${MODULE_VERSION}"`; the step "Install opm" of this job goes; `CUE_REGISTRY` replaces `OPM_REGISTRY`; `KUBECONFIG: /nonexistent` goes; the comments say who renders. The other jobs keep their opm CLI.
- [x] 2.4 The comment of `hack/controller-module/defaults.cue` names the renderer in place of `opm module build`.
- [x] 2.5 `references/release-units.md`, in the part on the module's release: the renderer under `hack/controller-module/manifest` renders the install manifest with the kernel that `go.mod` pins, no opm CLI does, a bump of library can change the manifest, and a recovery run uses the tag's renderer.
- [x] 2.6 Run `task workflows:scan`. It passes.
- [x] 2.7 Repeat the compare of `evidence/01-kernel-render-compare/compare.sh.txt` once on the branch, with the opm CLI that `.opm-cli-version` names and the renderer of the branch: equal bytes for the module directory and for the published version 0.1.2. When the bytes differ, stop and report: the manifest must not change in this change.
- [x] 2.8 Gates: `task dev:fmt dev:vet dev:lint dev:test` pass.
