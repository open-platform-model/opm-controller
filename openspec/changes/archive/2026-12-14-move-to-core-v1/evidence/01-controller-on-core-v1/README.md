# The controller on core 1: what a trial move measured

A side step of the plan, made on 2026-12-13. It settles what the move of the controller to core 1.2.0 touches, how each pin moves, and in which order the controller, its install module and the cli can move.

## Setup

- A scratch copy of `opm-controller` at `origin/main` (`50d571c7`, later compared with `f7d32cef`, which differs only in `.opm-cli-version`).
- The kernel on core 1: a `replace` of `github.com/open-platform-model/library` to the built branch of library's move (local head `d581dff2`), then `go mod tidy`. The released library is still `v1.0.0-beta.10`, on core 2.
- The released cli `v1.0.0-beta.14`, built from its tag. Its kernel is on core 2.
- Registries, read only: `CUE_REGISTRY` and `OPM_REGISTRY` set to `testing.opmodel.dev=ghcr.io/open-platform-model,opmodel.dev=ghcr.io/open-platform-model,registry.cue.works`. Nothing was published, and no local registry ran.
- Envtest: `KUBEBUILDER_ASSETS` as an absolute path, `OPM_TEST_REGISTRY_FORCE=1`.

## 1. The Go code needs no change

`go build ./...` and `go vet ./...` pass against the library branch with no edit. No Go file outside the tests names the core path. `go mod tidy` raises `golang.org/x/mod` from `v0.41.0` to `v0.42.0`, because library's `main` requires it.

`TestFluxOrderMessageNamesThePins` fails in the scratch copy only: it reads the library version from the build information, and a `replace` to a folder has none.

## 2. The kernel on core 1 with today's fixtures and today's install module

Command: `go test $(go list ./... | grep -v /e2e) -count=1` with `OPM_TEST_CATALOG_VERSION=4.9.0`.

- Pass: `cmd`, `internal/controller`, `internal/inventory`, `internal/metrics`, `internal/platform`, `internal/reconcile`, `internal/shrink`, `internal/source`, `internal/status`, `internal/version`, `test/fixtures`, `test/integration/apply`, `test/integration/crdvalidation`, `test/rbac`.
- `internal/render`: three tests fail. Their module imports only core 2, and the kernel makes the instance on core 1: `cannot find module providing package opmodel.dev/core@v1`.
- `test/integration/controllermodule`: 33 of 37 specs fail with the same error. The suite renders `modules/opm_controller` from the tree with the controller's own kernel, on a platform at the module's own catalog pin.
- `test/integration/reconcile`: 16 of 203 specs fail. Eleven render a published fixture that holds only core 2. Five build a platform with a catalog that is built on an old core 2 release (catalog 4.0.0 in the skew specs, the backup catalog fixture on core `v2.0.0-beta.1`): `#catalog.provides: field not allowed`.

So a module needs core major 1 in its dependency list, and a platform on core 1 cannot hold a catalog that is built on an old core 2 release.

## 3. Every fixture crosses with the `cue` module commands

In each of the six fixture modules and the two fixture catalogs: the import text `opmodel.dev/core@v2` became `opmodel.dev/core@v1`, then `cue mod get opmodel.dev/core@v1.2.0 opmodel.dev/catalogs/opm@v4.9.0` (the catalog only where the file pins it) and `cue mod tidy`. Each module file then holds `opmodel.dev/core@v1` at `v1.2.0` and no core 2, and `cue vet ./...` passes in each.

With the released cli `v1.0.0-beta.14`:

- `opm module version set` and `opm catalog version set` work on a fixture on core 1.
- `opm module publish --dry-run` and `opm catalog publish --dry-run` exit 0 for all eight fixtures at their new versions.
- `opm module build` fails on a module that holds only core 1 (`import failed ... opm-synth-instance`). Its kernel makes the instance on core 2.

The four modulepackage fixtures were not crossed for real. Their module file pins a fixture version that is new in the change, so `cue mod tidy` there needs a registry that holds it: the repo's seeded local registry. The plan ran no local registry.

## 4. The install module binds to the kernel of the tree

`modules/opm_controller` crossed the same way (`cue mod get opmodel.dev/core@v1.2.0 opmodel.dev/catalogs/opm@v4.9.0`, `cue mod tidy`, the one import line).

- `go test ./test/integration/controllermodule/` passes with the kernel on core 1.
- `opm module publish --dry-run .` with the released cli: the kernel loader accepts the module, and the only refusal is the version that is already published.
- `opm module build . --name opm-controller -n opm-system -f ../../hack/controller-module/defaults.cue` with the released cli fails (`import failed`).

No state of the module renders under both kernels: the suite and each tool render on a platform at the module's catalog pin, and the catalog's core major must be the kernel's.

## 5. The record: the same objects before and after

A throwaway spec in `test/integration/controllermodule` (not in the repo) rendered five modules from their directories, with default values, and wrote one sha256 over the rendered objects of each. It ran twice:

- Before: `origin/main` `f7d32cef`, library `v1.0.0-beta.10` (core `v2.0.0-beta.4`), catalog `v4.8.0`, modules on core 2.
- After: the scratch copy, the library branch (core `v1.2.0`), catalog `v4.9.0`, modules on core 1. The fixture versions were set back to those of `main` for this run, so that the version labels are equal.

| Module | Objects | sha256, equal in both runs |
| --- | --- | --- |
| `modules/opm_controller` | 22: 10 ClusterRole, 2 ClusterRoleBinding, 4 CustomResourceDefinition, Deployment, Namespace, Role, RoleBinding, Service, ServiceAccount | `cc2d62e3f89f26ff3effd93d67cd392451f380f08e052d4c4923fe97eae4723f` |
| `hello` | 1: ConfigMap | `0a0c988abbf426d4ee2299a25f8686135f3b1f941b258270dddf1877dbfcf921` |
| `hello_web` | 1: Deployment | `cb66deacca6580ee122b9c7a007e690fd7a61473e4cb9f84a5ce8302dbb04879` |
| `podinfo` | 2: Deployment, Service | `b9c868db0e1b6eda9fa06412703be34332662342655060629809f6387ce8af17` |
| `redis` | 3: PersistentVolumeClaim, Service, StatefulSet | `0f67b8970860e6af50bee81da8b6be14bfaef0c78db5731baf7ac97cefcc3ada` |

Command, in each copy: `RECORD_OUT=<file> go test ./test/integration/controllermodule/ -count=1 -ginkgo.focus 'Record of the move'`.

## 6. The cascade task after the crossing

The planned edit of the cascade files is `cascade/cascade-files.patch`; the results are the `*.planned` files beside it. Only the core key changes, in four scripts and two data files of the suite.

With that edit, the crossing of point 3 and 4, and `.cascade-hold` removed:

- `CASCADE_ALLOW_DIRTY=1 task -x deps:cascade` (the resolver of the org workflow repo at `bb1a288`) exits 0 with no warning. It advances the version of the six fixture modules and of the provider catalog with the pinned cli, moves the fixture version in each consumer as text, and moves the catalog in the sample Platform and in `CatalogVersion()` to `4.9.0`. A second run exits 3.
- It does not advance the backup catalog fixture, which is outside the task by design, and it does not replace the core 2 block in a modulepackage's module file.
- `task -x deps:cascade:module` exits 3: the install module has nothing to move.
- `.tasks/cascade/pins.sh WORKTREE` and `.tasks/cascade/module-pins.sh WORKTREE` print core under `opmodel.dev/core@v1` at `v1.2.0`.
- `CASCADE_TEST_SET=offline task -x deps:cascade:test`: 17 of 17 pass. For this run the four modulepackage module files were given the core 1 block by hand in the scratch copy, as a stand-in for the seeded step; with the core 2 block left in them, the scenario of the consumer that follows a core ahead fails.
- The full set, `task -x deps:cascade:test` with the real resolver for the scenarios that need it: 22 of 22 pass, with the same stand-in.
- The resolver's check of the steering files accepts the planned `.cascade-frozen` (`cascade/cascade-frozen.planned`), and the offline tests of the wiring and of the install module's release gate pass.
- With every fixture moved, the Go suites other than the registry-backed reconcile suite pass, apart from eight platform specs that need the provider catalog's new version in a registry.

## 7. The tests that need something older

- The skew specs and the generation-defect spec take catalog `4.0.0` as a published build older than the fixtures'. On core 1 the platform does not build with it (point 2). The only catalog release on core 1 is `4.9.0`.
- The backup catalog fixture pins core `v2.0.0-beta.1` on purpose, as a catalog from before the `provides` field. Core major 1 has no release before `1.2.0` that builds a catalog (library's plan measured core `1.1.0`).
- `internal/reconcile/resolution_test.go` proves the mapping of a skew error to the status with a made error value, with no registry.

## 8. What runs the pinned cli or the kernel on the install module

| Place | What it runs | With the module on core 1 and the cli pin on core 2 |
| --- | --- | --- |
| `test/integration/controllermodule` (in `task dev:test`) | The controller's kernel | Passes |
| `test/e2e/registry_auth_test.go` | The controller's kernel on the module directory | Not run in the plan |
| `controller-module.yml`, "Install manifest on a fresh cluster" (pull requests that touch the module, its tools or `.opm-cli-version`) | `opm module build` | Fails |
| `release.yml`, the identity step of the module's release pull request | `opm module version set` | Works |
| `release.yml`, `module-publish` | `opm module publish --version` | The gates pass in a dry run |
| `release.yml`, `module-manifest` | `opm module build` from the registry | Fails; the release stays a draft |
| `module-deps.yml` | `task -x deps:cascade:module` | Works, nothing to move |

The cli's required cluster test runs a full `opm controller install`, which renders the pinned install module with the cli's kernel. So a cli on core 1 needs an install module on core 1 in the registry, and the install module's release needs a cli on core 1 for its manifest step.

## 9. `main` after the release of catalog 4.9.0

No test and no test job of this repo resolves the newest catalog. The tests read `fixtures.CatalogVersion()`, the cluster tests apply the sample Platform, and the install module renders at its own pin. The cascade jobs resolve the newest catalog, and the hold stops them. The runs on `main` at `f7d32cef` after the release were green (Tests, Lint, Release, Docs, Cite lint); the cluster test run of that commit was still in progress when the plan read it.

## Not measured

- A run of the registry-backed reconcile specs on the moved fixtures, and the crossing of the modulepackages: both need the seeded local registry.
- The cluster tests.
- A render by a cli on core 1: none exists yet. The claim on the cli's install test rests on the controller's suite, which uses the same kernel.
