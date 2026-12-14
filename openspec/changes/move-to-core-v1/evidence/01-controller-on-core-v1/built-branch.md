# The record on the built branch: the same objects before and after

This is the record of task 1.13. It repeats the method of section 5 of `README.md` on the built branch.

## The two controllers

| | Before | After |
| --- | --- | --- |
| Tree | `origin/main` `377f3a22` | the branch `move-to-core-v1` at `2d88706a`, with the uncommitted production changes of the build |
| Library | `v1.0.0-beta.10` | `v1.0.0-beta.11` |
| Core | `opmodel.dev/core@v2` at `v2.0.0-beta.4` | `opmodel.dev/core@v1` at `v1.2.0` |
| Catalog | `opmodel.dev/catalogs/opm@v4` at `v4.8.0` | `opmodel.dev/catalogs/opm@v4` at `v4.9.0` |

The core and the catalog are those of `modules/opm_controller/cue.mod/module.cue` in each tree. In the branch copy the `identity` version of `hello`, `hello_web`, `podinfo` and `redis` was set back to the value of `main` (`0.0.15`, `0.1.13`, `0.1.14`, `0.1.17`), so that the version labels are equal in both runs.

## The five modules

Each module was rendered from its directory with default values, in a scratch copy of each tree, with the registry mapping that sends `testing.opmodel.dev` and `opmodel.dev` to `ghcr.io/open-platform-model`. One throwaway spec in `test/integration/controllermodule` (never in the repo) wrote one sha256 over the sorted rendered objects of each module. Command, in each copy: `RECORD_OUT=<file> go test ./test/integration/controllermodule/ -count=1 -ginkgo.focus 'Record of the move'`.

| Module | Objects | sha256 on `origin/main` | sha256 on the built branch | Equal |
| --- | --- | --- | --- | --- |
| `modules/opm_controller` | 22: 10 ClusterRole, 2 ClusterRoleBinding, 4 CustomResourceDefinition, Deployment, Namespace, Role, RoleBinding, Service, ServiceAccount | `cc2d62e3f89f26ff3effd93d67cd392451f380f08e052d4c4923fe97eae4723f` | `cc2d62e3f89f26ff3effd93d67cd392451f380f08e052d4c4923fe97eae4723f` | yes |
| `hello` | 1: ConfigMap | `0a0c988abbf426d4ee2299a25f8686135f3b1f941b258270dddf1877dbfcf921` | `0a0c988abbf426d4ee2299a25f8686135f3b1f941b258270dddf1877dbfcf921` | yes |
| `hello_web` | 1: Deployment | `cb66deacca6580ee122b9c7a007e690fd7a61473e4cb9f84a5ce8302dbb04879` | `cb66deacca6580ee122b9c7a007e690fd7a61473e4cb9f84a5ce8302dbb04879` | yes |
| `podinfo` | 2: Deployment, Service | `b9c868db0e1b6eda9fa06412703be34332662342655060629809f6387ce8af17` | `b9c868db0e1b6eda9fa06412703be34332662342655060629809f6387ce8af17` | yes |
| `redis` | 3: PersistentVolumeClaim, Service, StatefulSet | `0f67b8970860e6af50bee81da8b6be14bfaef0c78db5731baf7ac97cefcc3ada` | `0f67b8970860e6af50bee81da8b6be14bfaef0c78db5731baf7ac97cefcc3ada` | yes |

The five values equal those of the trial in section 5 of `README.md`.

## The install manifest

`task controller-module:manifest`, run in each copy with the same registry mapping, exit 0 on both. Each output has 2127 lines.

| Tree | sha256 of the output |
| --- | --- |
| `origin/main` `377f3a22` | `7bc95d6d4657d5beb2957c8f45d5e1636b1c4cce606b88be2514c46c8363a12d` |
| the built branch | `7bc95d6d4657d5beb2957c8f45d5e1636b1c4cce606b88be2514c46c8363a12d` |

Both equal the value in `../02-renderer-on-core-v1/README.md`.
