# Design

## Context

- The install manifest, `install.yaml`, is the render of the controller module `opmodel.dev/modules/opm_controller` at its default values, as the instance `opm-controller` in the namespace `opm-system`. It is one asset of each module release, and users apply it with `kubectl`.
- Two steps render it today, both with the opm CLI that `.opm-cli-version` names: the step "Render the module at its defaults" of `controller-module.yml` (a module directory), and the step "Render the install manifest from the published module" of the `module-manifest` job in `release.yml` (the published version, from the registry).
- A CLI renders only a module on the core major of its own kernel. The CLI's required cluster test installs the controller from the published controller module. So across a core major, the module's release waits for a CLI and the CLI waits for the module's release.
- The controller's own kernel already renders the module: the suite `test/integration/controllermodule` generates a platform from the module's catalog pin and renders the directory, and holds the result against a kustomize build of `config/default`.
- Every other step that runs the pinned CLI (the version step, the publishes and their gates, the test workflows, the cascade task) works across a core major, as the trial of the controller's move to core 1 measured. Those steps stay.

## Goals / Non-Goals

**Goals:**

- No step that renders the install manifest runs the opm CLI.
- The manifest keeps its bytes: the same objects, order, YAML form and labels as the CLI wrote.
- The kernel that renders and the module that it renders always come from one tree.
- The change stays small and releases nothing.

**Non-Goals:**

- No change to the controller module, to the controller's code or to what a release publishes.
- No change to the steps that set a version or publish with the opm CLI. `.opm-cli-version` stays.
- No shared render package for the integration suite. The suite keeps its helper.
- No move to core 1. That is the next change, and this one lands before it.

## Research & Decisions

The decisions stand in `decisions.md`. This section holds what the research found.

### The kernel's render against the CLI's

**Context**: The change is only safe when the new render gives what the old one gave.
**Explored**: A trial program in a scratch copy of the repo at `main`, against the released CLI `v1.0.0-beta.14` run as the workflows run it, and against the published `install.yaml` of `opm_controller-v0.1.2`. The folder is `evidence/01-kernel-render-compare/`.
**Finding**: Equal bytes in each compare: the module directory of `main` (2127 lines, 22 objects), the published version 0.1.2 from the registry, and the published asset of the release against the kernel's render of 0.1.2. `manifest-order.sh` and `manifest-image.sh` pass on the kernel's manifest.

### What the CLI does around the kernel

**Context**: Equal bytes need the same inputs to the kernel and the same writer.
**Explored**: The CLI's code at its tag: how it loads values, generates the platform, renders, and writes.
**Finding**: The CLI does five things. It loads each values file as one source. It generates a platform from the module's own `cue.mod/module.cue`: one enabled entry for each catalog pin, and the closure of those pins plus core. It renders with the runtime name `opm-cli`, which sets the label `app.kubernetes.io/managed-by` on every object. It refuses two objects with one identity. It sorts the exported objects by weight, then namespace, then name, and writes each with the YAML library `gopkg.in/yaml.v3`, with `---` between two documents. The name and the module path of the generated platform do not reach the manifest.

### What the library gives

**Context**: The CLI relies on the library for structure, and a front end owns only presentation.
**Explored**: The public packages of the library at the pinned version, `v1.0.0-beta.10`.
**Finding**: The library gives every step of structure: the kernel's acquire, instance and render calls, the platform generator (`platformmodule`), and for objects `object.Duplicates`, `object.Resources`, `object.Export` and `object.Weight`. It gives the runtime name as `labels.ManagedByCLI`. It has no writer of a manifest file. The sort by weight, namespace and name and the YAML writer are the CLI's, about thirty lines.

### The YAML library

**Context**: The writer needs the YAML encoder that gives the CLI's form.
**Explored**: The repo's Go module files, and the library check in `evidence/02-yaml-library-check/`.
**Finding**: `go.yaml.in/yaml/v3 v3.0.5` is in `go.mod` as an indirect dependency. It writes the same bytes as the CLI's `gopkg.in/yaml.v3`. With the trial program in the tree, `go mod tidy` moves that one line to the direct block and changes nothing else. `sigs.k8s.io/yaml`, which the tests use, writes another indent. The library sheet has no flag.

### The recovery run

**Context**: A recovery run takes its scripts from `main` and its tree from the tag.
**Explored**: The `module-manifest` job of `release.yml`.
**Finding**: The job unpacks `main`'s `hack/controller-module` and `.github/scripts` as plain files outside the tree. A Go program needs the Go module files of the tree it runs in. So the renderer can only run from the checked-out tag. A tag that was cut before this change holds no renderer. All three module releases so far are published, and none is a draft.

## Decisions

The decisions of this change stand in `decisions.md`.

## The form in files

### Reconcile phases

- **Source**, **Render**, **Apply**, **Prune**, **Status**: no change. The controller's code is not touched.

### The renderer

A Go package and its command, under the code owners of the release machinery:

```text
hack/controller-module/manifest/            package manifest: Render and Write
hack/controller-module/manifest/cmd/        package main: the command
hack/controller-module/manifest/testdata/   the golden file of the writer
```

The shape of the package, as Go pseudo-code. The names inside are the builder's.

```go
// Source names what to render.
type Source struct {
    Dir     string // a module directory; rendered when Version is empty
    Version string // a published version of the controller module, from the registry
    Values  string // the values file
}

func Render(ctx context.Context, src Source) ([]*unstructured.Unstructured, error) {
    k := kernel.New()                               // the registry comes from CUE_REGISTRY
    mod := acquire(ctx, k, src)                     // from Dir, or from the registry at Version
    inst := k.SynthesizeInstance(ctx, kernel.InstanceInput{
        Module: mod, Name: "opm-controller", Namespace: "opm-system", Values: values(src),
    })
    plat := platformFromPins(ctx, k, mod)           // platformmodule: the module's own catalog pins
    res := k.Render(ctx, kernel.RenderInput{
        Instance: inst, Platform: plat, RuntimeName: labels.ManagedByCLI,
    })
    if dups := object.Duplicates(res.Compiled); len(dups) > 0 {
        return nil, &object.DuplicateIdentitiesError{Duplicates: dups}
    }
    return exported(object.Export(object.Resources(res.Compiled)))
}

func Write(w io.Writer, objs []*unstructured.Unstructured) error {
    sort(objs)                                      // object.Weight, then namespace, then name
    for i, o := range objs {
        if i > 0 { fmt.Fprint(w, "---\n") }
        b, _ := yaml.Marshal(o.Object)              // go.yaml.in/yaml/v3
        w.Write(b)
    }
}
```

The two sources share every line after the module is acquired. The command renders and writes into memory, and copies to standard output only when all of it is there.

What this repo now owns as presentation: the sort by weight, namespace and name, the `---` line between two documents, and the choice of the YAML encoder. The values (`hack/controller-module/defaults.cue`, which is `values: {}`), the instance name and the namespace were inputs of the workflow steps before, and are inputs of the renderer now. Everything else is the library's.

### The workflow steps

The pull request job, after the change:

```yaml
on:
  pull_request:
    paths:
      - 'modules/opm_controller/**'
      - 'hack/controller-module/**'
      # The Go module files pin the kernel that renders.
      - 'go.mod'
      - 'go.sum'
      - '.github/workflows/controller-module.yml'

      - name: Render the module at its defaults
        run: |
          mkdir -p "${RUNNER_TEMP}/module"
          go run ./hack/controller-module/manifest/cmd > "${RUNNER_TEMP}/module/install.yaml"
          hack/controller-module/manifest-order.sh "${RUNNER_TEMP}/module/install.yaml"
          hack/controller-module/manifest-image.sh "${RUNNER_TEMP}/module/install.yaml"
```

The manifest job of the release, after the change:

```yaml
      - name: Render the install manifest from the published module
        run: |
          mkdir -p "${RUNNER_TEMP}/module"
          go run ./hack/controller-module/manifest/cmd --version "${MODULE_VERSION}" \
            > "${RUNNER_TEMP}/module/install.yaml"
          "${TOOLS}/hack/controller-module/manifest-order.sh" "${RUNNER_TEMP}/module/install.yaml"
          "${TOOLS}/hack/controller-module/manifest-image.sh" "${RUNNER_TEMP}/module/install.yaml"
```

- Both workflows set `CUE_REGISTRY` in place of `OPM_REGISTRY`, with the same value. The kernel reads `CUE_REGISTRY`.
- Neither job installs the opm CLI. The pull request job still installs kind. The release job keeps its Go setup with no Actions cache, and its GHCR login.
- The `go run` line of the release has no `${TOOLS}` prefix: it runs in the checked-out tag. The two check scripts keep the prefix, so they are `main`'s in a recovery run.
- `KUBECONFIG: /nonexistent` goes: the renderer has no code that reads a cluster.

### The task

`task controller-module:manifest` runs the command from the repo root and passes the options after `--` through. It prints the manifest.

## Risks / Trade-offs

- **The render of a published version has no test.** The suite renders a directory. A test of the registry source would need a published version on the kernel's core major, and between the move to core 1 and the module's next release there is none. The two sources differ in one call of the kernel, the evidence run proved that call once, and a failed render in a release leaves a draft and publishes nothing wrong.
- **Nothing compares with the CLI after the change.** If a later CLI changes its order, its YAML form or its runtime name, `opm module build` and `install.yaml` differ, and no check reports it. Both stay correct manifests. The golden file locks the form on this side.
- **A tag cut before this change has no renderer.** A recovery run for such a tag fails at the render step with Go's message that the directory is missing. "Re-run failed jobs" on the tag's own run still works, because it uses the workflow of the tag. The safe order is to merge this change before the pending release pull request of the controller module.
- **The label names the CLI.** Every object carries `app.kubernetes.io/managed-by: opm-cli` though no CLI rendered it. That is what the published manifests carry, and what every render of the CLI writes.
- **More runs of the cluster job.** Each pull request that moves a Go dependency now runs "Install manifest on a fresh cluster". The job is not a required check.
- **The refusal of two objects with one identity has no test of its own.** The renderer calls the library's check as the CLI calls it. The suite's spec on the 22 fixed names of the install already fails on a module that renders such a pair.
- **Two generators of the platform.** The suite's helper and the renderer both generate a platform from the module's pins. The new spec of the suite compares their objects, so a difference shows.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| Manifest writer | `manifest.Write` with a fixed set of objects, against a golden file | A wrong order, a wrong or missing `---` line, a form that a bump of the YAML library changes | What the kernel renders | None |
| Install module render | `manifest.Render` on the module directory and on a scratch copy of it, inside the suite `test/integration/controllermodule`, against the suite's own render | Wrong values, a wrong instance name or namespace, a platform that is not the one of the module's pins, a dropped object, a wrong managed-by label, debug values that reach the manifest | The render of a published version; the CLI's bytes after this change | The module registry: GHCR, or the job-local registry of a pull request. Real, as in the rest of the suite |
| Render command | The command's entry function, with a directory that holds no module | Output on a failed render, a wrong exit code | Whether a workflow passes the right options | None |
| Workflow steps | A Go test that reads `controller-module.yml` and `release.yml`; and the job "Install manifest on a fresh cluster", which runs on the pull request of this change | A step that runs `opm module build` again, a render from `main`'s copy in the release, a missing or stale path of the pull request job, a manifest that gives no running controller | The first real run of the release job | The job: GitHub Actions and a kind cluster |
| Published version render | Not proven by a test | Nothing before a release | A test needs a published version of the module on the kernel's core major, and there is none between a move to a new core major and the module's next release. The evidence run proved the call once, and each release runs it | The module registry |

## Interface sheet

Settled at Program design.

### Manifest writer

- Names: `manifest.Write(w, objs)` in the package `github.com/open-platform-model/opm-controller/hack/controller-module/manifest`.
- A caller must know: the objects may come in any order, and the writer may reorder the slice it gets. The result on `w` is the manifest: the objects by the apply weight of their kind, then by namespace, then by name, each as one YAML document, with a line `---` between two documents and none before the first.
- Hidden: the YAML encoder and the weight table, which is the library's.

### Install module render

- Names: `manifest.Render(ctx, manifest.Source{Dir, Version, Values})` in the same package.
- A caller must know: with an empty `Version` it renders the module directory `Dir`. With a `Version` it renders that published version of `opmodel.dev/modules/opm_controller`, on the major path of that version, from the registry that `CUE_REGISTRY` maps. `Values` is the path of the values file. The instance is always `opm-controller` in `opm-system`. The platform is generated from the module's own pins, and no cluster is read. The result is the rendered objects, each with the label `app.kubernetes.io/managed-by: opm-cli`. It returns an error and no object when the render cannot be made.
- Hidden: the kernel calls, the platform generator, the export, and the runtime name constant.

### Render command

- Command: `go run ./hack/controller-module/manifest/cmd`, from the repo root. The task `task controller-module:manifest` runs the same command, with the options after `--`.
- Options: `--dir <module directory>`, default `modules/opm_controller`. `--version <X.Y.Z>`: render that published version in place of the directory. `--values <file>`, default `hack/controller-module/defaults.cue`.
- A caller must know: `CUE_REGISTRY` must map `opmodel.dev`. The command needs Go and nothing else.
- Exit code 0: the whole manifest is on standard output.
- Exit code 1: the call or the render failed. One message is on standard error, and standard output holds nothing.
- Hidden: the package above.

### Workflow steps

- Names: the workflow `Controller module` (`controller-module.yml`) with the job "Install manifest on a fresh cluster" and its step "Render the module at its defaults"; the job "Attach the controller module's install manifest" (`module-manifest`) of `release.yml` with its step "Render the install manifest from the published module".
- A caller must know: the pull request job starts on a change under `modules/opm_controller/` or `hack/controller-module/`, of `go.mod`, of `go.sum` or of its own workflow file. Both render steps run the render command of the checked-out tree, and the release passes `--version` with the module version. Neither runs the opm CLI. In a recovery run the renderer is the tag's, and the order check and the image check are `main`'s.
- Hidden: nothing.

## Libraries

Settled at Program design.

- go `go.yaml.in/yaml/v3` `v3.0.5`, known: the repo has it at this version as an indirect dependency, and it becomes a direct one. Sheet: `evidence/02-yaml-library-check/sheet.md`.

## Docs

Settled at Slices and tests.

### New

- A reader must learn that `task controller-module:manifest` renders the install manifest with the kernel of the tree: a row in the task table of `AGENTS.md`.
- A reader must learn that the install manifest is rendered by the renderer under `hack/controller-module/manifest` with the kernel that `go.mod` pins, by no opm CLI, that a bump of library can therefore change the manifest, and that a recovery run uses the tag's renderer: the part on the module's release in `references/release-units.md`.

### Changed

- The render of the install manifest in the comment of `hack/controller-module/defaults.cue` and in the comments of `controller-module.yml` and of the `module-manifest` job of `release.yml`. Search for `opm module build`, `cli pin decides` and `OPM_REGISTRY`.

### Retired

- `opm module build` as the render of the install manifest, in the workflows and under `hack/`. The command in `modules/opm_controller/README.md` stays: it is a user's command, and this change does not touch the module's folder.

### Removed

none

## Slices

### S1: The renderer

Delivers: Render of a directory equals the kernel's render; Module debug values are not used; Failed render writes nothing; Fixed objects give fixed bytes; Managed-by label
Seam: Manifest writer; Install module render; Render command
May affect: none
Depends on: none
Done when: `task check:commit` passes, `go test ./hack/controller-module/...` passes, the suite `test/integration/controllermodule` passes with a registry and `OPM_TEST_REGISTRY_FORCE=1`, and the output of `task controller-module:manifest` passes `manifest-order.sh` and `manifest-image.sh`.
Evidence: `evidence/01-kernel-render-compare/README.md` (equal bytes with the CLI and with the published asset, and the five things the CLI does around the kernel); `evidence/01-kernel-render-compare/main.go.txt` (the trial program that gave those bytes); `evidence/02-yaml-library-check/sheet.md` (the library sheet, outside tool)

### S2: The workflows call the renderer

Delivers: No render step runs the opm CLI; Kernel pin starts the proof; Renderer stays the tag's; Fixed script runs against the tag
Seam: Workflow steps
May affect: none
Depends on: S1
Done when: the Go test that reads the two workflows passes, `task check:commit` and `task workflows:scan` pass, and the compare of `evidence/01-kernel-render-compare/compare.sh.txt`, run once on the branch with the CLI that `.opm-cli-version` names, gives equal bytes for the directory and for the published version.
Evidence: `evidence/01-kernel-render-compare/compare.sh.txt` (the compare to repeat on the branch); `evidence/01-kernel-render-compare/README.md` (what the compare gave on `main`)
