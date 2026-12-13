# The kernel's render of the install module against the cli's

## Hypothesis

A small Go program in the controller repo that renders the install module with the repo's own kernel (library `v1.0.0-beta.10`, core 2) writes the same bytes as `opm module build` of the released cli `v1.0.0-beta.14`.

## Setup

- A scratch worktree of `opm-controller` at `origin/main` `f7d32cef`, never committed.
- `main.go.txt` of this folder, copied into the scratch worktree as `hack/controller-module/manifest/main.go`. It is not a Go file here, so the repo's build, lint and tests do not load it.
- The cli binary `opm version 1.0.0-beta.14 (d48ebc63)`, built from the cli's tag with go1.26.10. It ran with a fresh `HOME`, without `OPM_CONFIG`, and with `KUBECONFIG=/nonexistent`, as the workflows run it.
- Registry for both: `opmodel.dev=ghcr.io/open-platform-model,registry.cue.works` (`OPM_REGISTRY` for the cli, the same value for the program).
- The published install manifest: the asset `install.yaml` of the release `opm_controller-v0.1.2`, which the cli `v1.0.0-beta.13` rendered in the release workflow.

What the program does, in the order of the cli's own code at the tag (`internal/workflow/render`, `internal/platform/moduledeps.go`, `internal/output/manifest.go`):

1. Acquire the module, from its directory or from the registry.
2. Load `hack/controller-module/defaults.cue` as the one values source and make the instance `opm-controller` in `opm-system`.
3. Generate a platform from the module's own `cue.mod/module.cue`: one enabled entry for each catalog pin, and the closure of those pins plus core.
4. Render with the runtime name `opm-cli` (the library's `labels.ManagedByCLI`).
5. Refuse two objects with one identity, export the objects, sort them by weight, then namespace, then name, and write each with `yaml.Marshal` of `go.yaml.in/yaml/v3`, with `---` between two documents.

## Run

`compare.sh.txt` holds the commands. In short:

```sh
# the cli, as the pull request job runs it
(cd modules/opm_controller && opm module build . --name opm-controller -n opm-system \
  -f ../../hack/controller-module/defaults.cue) > cli-dir.yaml
# the cli, as the release runs it
opm module build opmodel.dev/modules/opm_controller --version 0.1.2 \
  --name opm-controller -n opm-system -f hack/controller-module/defaults.cue > cli-reg.yaml
# the kernel
go build -o manifest ./hack/controller-module/manifest
./manifest --dir modules/opm_controller --name opm-controller --namespace opm-system \
  --values hack/controller-module/defaults.cue > kernel-dir.yaml
./manifest --module opmodel.dev/modules/opm_controller@v0 --version 0.1.2 --name opm-controller \
  --namespace opm-system --values hack/controller-module/defaults.cue > kernel-reg.yaml
cmp cli-dir.yaml kernel-dir.yaml
cmp cli-reg.yaml kernel-reg.yaml
cmp release-asset-install.yaml kernel-reg.yaml
```

## Outcome

`sha256.txt` holds the hashes.

| Compare | Result |
| --- | --- |
| The module directory of `main`: cli against kernel | Equal bytes (2127 lines, 22 objects) |
| The published module 0.1.2 from the registry: cli against kernel | Equal bytes |
| The published `install.yaml` of `opm_controller-v0.1.2` against the kernel's render of 0.1.2 | Equal bytes |
| The kernel's render with another name and module path of the generated platform | Equal bytes: the platform's name does not reach the manifest |

The two existing gates pass on the kernel's manifest as they do on the cli's: `manifest-order.sh` (the Namespace and 4 CRDs first, 22 objects) and `manifest-image.sh`.

Other facts of the run:

- `go mod tidy -diff` after the program is added: one line moves. `go.yaml.in/yaml/v3 v3.0.5` goes from the indirect block to the direct block. No version changes and no module is added.
- The runtime name decides the label `app.kubernetes.io/managed-by` on every object. With `opm-cli` the bytes are equal. Any other name changes that one label on all 22 objects.
- The library has no public writer of a manifest file. It gives `object.Duplicates`, `object.Resources`, `object.Export` and `object.Weight`. The cli owns the sort by weight, namespace and name, and the YAML writer.

Not run: no kind cluster, and no render on core 1.

Hypothesis held. The kernel's manifest has the same sha256 as the cli's in both modes, and as the published asset of the last release.
