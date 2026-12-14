# Design

## Context

The controller renders through the library's Kernel and reads the result with the library's Kubernetes tier, `opm/k8s/object`. Until library 1.0.0-beta.11 the kernel returned each rendered object as a live CUE value. The tier wrapped it in `object.Resource`, and `object.Export` exported it from CUE and decoded it. A held value kept the whole CUE build in memory, so the controller dropped the resources right after the export and held its render slot until then.

Library 1.0.0-beta.12 makes the JSON of each object in the kernel, once, when it renders. `kernel.Compiled` holds `JSON []byte` in place of `Value`. In the tier, `Resource`, `NewResource`, `Resources` and `ToUnstructured` are gone, `Export` takes `[]*kernel.Compiled` and only decodes, and `ExportError` names the component and the transformer in place of a step and a resource.

The controller pins library 1.0.0-beta.11 and does not build on 1.0.0-beta.12. The cascade bot opened open-platform-model/opm-controller#367 for the pin. The bot moves pins and cannot change code. By the cascade rules only the shipped bump and test, fixture or release-tool edits ride a bot pull request, so the code moves in a hand-made pull request, which is this change.

A second change of this repo, `crds-cite-no-enhancement`, is in build at the same time. It changes comments of the API package, the generated CRD files and three other text files.

## Goals / Non-Goals

**Goals:**

- The controller builds and passes its tests on library 1.0.0-beta.12.
- A user sees no change: the same applied objects, render digests, inventory entries and condition reasons.
- The specs, the comments and the rendering note say what holds now: a render result holds JSON and no CUE value.

**Non-Goals:**

- A new window for the render slot. The result is small now, and the slot could end when the render returns. That is a change of memory behaviour with its own measurement, and it is not part of a pin move.
- The removal of the drop after the export. The conversion still takes the rendered objects off the result, so that their JSON does not live through apply.
- Any change to `modules/opm_controller`, to a CRD, to a flag or to a workflow.
- The cli. It moves in its own pull request after the controller release and the release of the install module.

## Research & Decisions

### The build on the new pin

**Context**: The plan must name every file that changes, because the tree builds only when all of them have moved.
**Explored**: A trial on a plain copy of the tree, in `evidence/01-manifest-bytes/README.md`. The pin was moved with `go get` and `go mod tidy`, the two commands that `task -x deps:cascade` runs for library.
**Decision**: Four production files and 24 test files change, in one slice.
**Rationale**: `go build ./...` failed in `internal/render/module.go`, `internal/render/kernel_module_renderer.go` and `hack/controller-module/manifest/manifest.go`. With those changed, `internal/reconcile/converted.go` failed on the step of the export error. The list of the 24 test files is in `evidence/01-manifest-bytes/files-that-name-the-old-api.txt`. The pin move changed only the library line of `go.mod` and its two lines of `go.sum`.

### The bytes of a render

**Context**: The title has no `!`, so no applied object and no stored digest may change. A changed render digest would make every instance apply again once after the upgrade.
**Explored**: The same trial rendered the install manifest of the controller on both library releases. The code of both releases was read at their tags.
**Decision**: The build repeats the compare once on the branch.
**Rationale**: The two manifests are equal byte for byte (22 objects, 2127 lines, the checksum in `evidence/01-manifest-bytes/sha256.txt`). Both releases make the JSON of an object with the same call on the same value. Only the place of the call moved, from the tier into the kernel. `RenderDigest` changed in a doc comment only, and the inventory entries come from the decoded objects. Library's own plan compared 248 objects and found equal bytes.

### The failures of the export

**Context**: The conversion gave a failed export one of two condition reasons, by the step that failed. The new error has no step.
**Explored**: `opm/k8s/object/export.go` and `opm/kernel/render_decode.go` of library 1.0.0-beta.12, and the function of `internal/reconcile` that gives a render error its reason.
**Decision**: Every error of the export is an apply failure. An output that will not export is a render failure, as before, and the render itself reports it.
**Rationale**: The new export fails only when bytes are not JSON, when JSON is not an object, or on a nil entry. The first two are the old decode step, which was an apply failure. A failed CUE export is now a transform error of the kernel's render, and the controller already gives every transform error the reason `RenderFailed`. In both releases the kernel refuses an output that is not concrete before it exports it, so no real render reached the old export failure, and none reaches the new one.

### The bot pull request

**Context**: open-platform-model/opm-controller#367 stays open while this change is in work.
**Explored**: The cascade rules of the repo and the publisher scripts of the org's `.github` repo.
**Decision**: This change does not touch the bot pull request, and sets no label on it.
**Rationale**: When the bot's branch has no diff against `main` any more, the publisher closes the pull request and deletes the branch. That is the state after this change merges. The label `deps-cascade:hold` says that a human is pushing to the bot's branch, and nobody does.

### The other change in build

**Context**: Two changes of one repo that build at the same time can meet in one file.
**Explored**: The task list and the diff of `crds-cite-no-enhancement`.
**Decision**: The two changes need no order between them.
**Rationale**: That change holds `api/v1alpha1`, the generated CRD files, the generated CUE data of the install module, `dist/install.yaml`, `cmd/main.go`, one sample, `AGENTS.md` and the spec `comment-rule-check`. This change holds none of them. The one that merges second merges `main` into its branch first, as every pull request does.

## Decisions

See `decisions.md`.

## The form in files

### Reconcile phases

- Source: no change.
- Render: the renderer's result holds the kernel's compiled objects. The conversion of the result for apply, which runs inside the render slot, reads them with `object.Export`.
- Apply, Prune, Status: no change. They read the unstructured objects, the inventory entries and the digest of the conversion, as before.

### The pin

`task -x deps:cascade` moves the pin. It MUST change only the library line of `go.mod` and the two library lines of `go.sum`. When it moves another pin too (a new catalog, core or cli release that day), the build stops and reports, because that pin is not part of this change.

### The render result

```go
// internal/render/module.go
type RenderResult struct {
	// Resources is the ordered list of rendered Kubernetes objects, as the
	// kernel returned them: each holds the JSON of one object and the
	// instance, component and transformer that rendered it.
	Resources []*kernel.Compiled
	// ... the plain data of the render, unchanged
}
```

The adapter of `internal/render` refuses duplicate identities first, as today, and then puts `out.Compiled` on the result. It makes no copy and no conversion. The package no longer imports `opm/k8s/object` in `module.go`.

### The conversion

```go
// internal/reconcile/converted.go
func convertRender(result *render.RenderResult) (*convertedRender, error) {
	defer func() { result.Resources = nil }()
	exported, err := object.Export(result.Resources)
	result.Resources = nil
	if err != nil {
		return nil, exportFailure(err)
	}
	// the objects, the entries and the digest, as today
}

func exportFailure(err error) *conversionError {
	exportErr, ok := errors.AsType[*object.ExportError](err)
	if !ok {
		return &conversionError{reason: status.RenderFailedReason, step: "computing render digest", err: err}
	}
	err = fmt.Errorf("converting the object of component %q, transformer %q to unstructured: %w",
		exportErr.Component, exportErr.Transformer, exportErr.Err)
	return &conversionError{reason: status.ApplyFailedReason, step: "converting resources", err: err}
}
```

The branch for a failed CUE export goes. The failure of the render digest keeps its own function and its reason.

### The install manifest renderer

`hack/controller-module/manifest/manifest.go` calls `object.Export(res.Compiled)`. Nothing else in the package changes.

### The tests

- Each test package keeps the CUE source text of its objects. Its helper builds a `*kernel.Compiled` from the text: it compiles the text and puts the JSON that CUE exports on the compiled object, with the provenance where the test sets one. The helpers are in the files that hold them today, for example `internal/controller/testhelpers_test.go`, `test/integration/reconcile/suite_test.go` and `internal/reconcile/converted_test.go`.
- A test that read one object with `ToUnstructured()` reads it from `object.Export`.
- The two tests that read `Compiled.Value` to get the JSON (`test/integration/controllermodule/helpers_test.go` and `test/e2e/registry_auth_test.go`) read `Compiled.JSON`.
- In `internal/reconcile/converted_test.go`, the test of the two export steps becomes one test of JSON that is not an object. The test of a value that is not concrete goes, because such a value cannot become a compiled object any more. A new test gives the reason function a transform error whose cause starts with "exporting output to JSON".
- In `internal/render`, a new test walks the types that `RenderResult` can reach and fails on a type of the CUE SDK, and it reads the element type of `Resources` as `kernel.Compiled`.
- No expectation of a spec in the envtest suites changes: the same objects apply, the same inventory is recorded, the slot tests and the drop tests keep their assertions.

### The comments and the note

The comments of `internal/render/module.go`, `internal/render/kernel_module_renderer.go`, `internal/reconcile/converted.go`, `internal/reconcile/moduleinstance.go` and `internal/reconcile/modulepackage.go` say today that a rendered resource carries a CUE value that pins the build. Each is written again: the result holds the JSON of each object, the kernel made it when it rendered, and the conversion reads it. Enhancement citations in these comments stay as they are.

## Rollout

1. This pull request merges with the title `fix(deps): ...`. The cascade then closes the bot pull request.
2. The controller releases 1.0.0-beta.12, when the e2e suite is green on `main`. With `crds-cite-no-enhancement` merged too, that release holds both changes.
3. The release run opens the image pull request of the install module, and the module releases 0.2.1.
4. The cli moves to library 1.0.0-beta.12 in its own hand-made pull request and pins the new install module.

## Risks / Trade-offs

- The message of a Stalled condition for an output that will not export has other words: it is the kernel's transform error, not "computing render digest". The reason is the same. No real render reaches this failure.
- A nil entry in the list of compiled objects was a render failure and is now an apply failure. The kernel returns no nil entry.
- The compare of the install manifest is one render of one module. The envtest suites and the job that applies the manifest to a fresh cluster cover the rest.
- When `crds-cite-no-enhancement` merges first, the controller's release pull request shows a freshness warning for the library pin until this change merges. The warning is expected and is no reason to hold that pull request.
- The field `Resources` keeps its name and holds the kernel's type. A reader who knows the removed resource type may look for its methods.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| Render adapter | The adapter function of `internal/render`, with a kernel render result that the test builds | A compiled object that is copied, changed or lost on the way to the result; a duplicate identity that is not refused; a type of the controller's own for a rendered object; a CUE type on the result | What the kernel puts in the JSON | None |
| Render conversion | The conversion function of `internal/reconcile`, with a render result that the test builds | A digest or an apply object that is not from the one export; a missing inventory entry; rendered objects left on the result; a wrong reason or message for JSON that does not decode | The condition that the reconciler sets | None |
| Render failure reason | The function of `internal/reconcile` that gives a render error its condition reason, with the kernel's transform error | A reason other than `RenderFailed` for an output that will not export | The words of the message, which are the kernel's | None |
| Reconcile suites | The envtest suites of `internal/controller` and `test/integration/reconcile`, whose stub renderers hand a render result to the reconcilers | A rendered set that does not apply, is not recorded or does not reach Ready; a render slot that is free during the conversion; rendered objects that stay on the result | The kernel's real bytes | The API server of envtest, real. The module registry for the specs that render from it: real, and those specs skip without one |
| Install module render | The suite `test/integration/controllermodule`, and the pull request job "Install manifest on a fresh cluster" | An object that the renderer drops or changes; a manifest that gives no running controller | Equal bytes with the old pin | The module registry: GHCR, or the job-local registry. The job: GitHub Actions and a kind cluster |
| Bytes across the two library releases | Not proven by a test | Nothing in a test run | One test run cannot hold two versions of one Go module, and a recorded checksum of the manifest changes with every pin of the module. The compare ran once and gave equal bytes, and the build repeats it on the branch | The module registry |

## Interface sheet

Settled at Program design.

### Render adapter

- Names: `render.RenderResult`, its field `Resources` of the type `[]*kernel.Compiled`, and the two renderer interfaces of `internal/render` that return it.
- A caller must know: the list is the kernel's, in the kernel's order, with the same pointers. Each entry holds the JSON of one object and its instance, component and transformer. The bytes are read-only, because the export shares them. No type that the result can reach is a CUE type.
- Errors: a render whose objects share one apply identity returns the library's `*object.DuplicateIdentitiesError`, unchanged, and no result.
- Hidden: how the kernel is called, and the wording of the warnings.

### Render conversion

- Names: the conversion that both reconcilers run on a render result inside their render slot.
- A caller must know: it calls `object.Export` once. The result holds the render digest, one unstructured object per rendered object in input order, and one inventory entry per object. On every exit, the `Resources` of the render result are nil.
- Errors: when the export fails, the object is Stalled with the reason `ApplyFailed` and the message "converting resources: converting the object of component <name>, transformer <name> to unstructured: <cause>". When the render digest cannot be computed, the object is Stalled with the reason `RenderFailed` and a message that begins "computing render digest".
- Hidden: the library calls, and the build of the inventory entries.

### Render failure reason

- Names: the reason `RenderFailed` of the Stalled condition.
- A caller must know: an output that CUE cannot export to JSON fails the render. The error is the kernel's transform error, which names the component and the transformer, and its cause starts with "exporting output to JSON". Its reason is `RenderFailed`.
- Hidden: the other kinds of render error and their reasons, which do not change.

### Reconcile suites

- Names: `render.ModuleRenderer` and `render.PackageRenderer`, which a stub of a suite implements.
- A caller must know: a stub returns a `render.RenderResult` whose `Resources` are `*kernel.Compiled` values with JSON. The reconcilers apply the objects, record the inventory and the digests, and reach Ready, as before.
- Hidden: everything inside the reconcilers.

### Install module render

- Names: `manifest.Render` and the command `go run ./hack/controller-module/manifest/cmd`, also as `task controller-module:manifest`.
- A caller must know: nothing changes. The command needs `CUE_REGISTRY` to map `opmodel.dev`, writes the whole manifest to standard output with exit code 0, and writes nothing to standard output with exit code 1.
- Hidden: the export call.

## Libraries

Settled at Program design.

- Go module `github.com/open-platform-model/library`, version `v1.0.0-beta.12` (was `v1.0.0-beta.11`), known. Not checked: it is OPM's own module.

## Docs

Settled at Slices and tests.

### New

none

### Changed

- A render result holds the JSON of each rendered object and no CUE value; the kernel makes the JSON when it renders, and the conversion in the slot only reads it. Search `docs/RENDERING.md` for "rendered CUE values", "exported once" and "pin the whole build": the paragraph on `--max-concurrent-renders` says why the slot covers the conversion and where the heap peaks. Write it again for the new form, and claim no measured heap peak that was not measured on the new library.
- The step before apply reads rendered objects, not resources backed by CUE. Search `docs/RENDERING.md` for "become resources".

### Retired

- `object.Resource`, `object.Resources` and `ToUnstructured`: no doc and no comment names them.

### Removed

none

## Slices

### S1: The controller on library 1.0.0-beta.12

Delivers: No local copy; Digest and apply objects from one export; Inventory entries from the same export; Export failure keeps its reason; Decode failure keeps its reason; A compiled object reaches the result unchanged; One compiled-output type; Distinct identities pass; Conversion runs while the slot is held; A panicking render frees its slot; No rendered value without a slot; A ModuleInstance reconcile drops the rendered resources; A ModulePackage reconcile drops the rendered resources; Order-independent; Content sensitivity
Seam: Render adapter; Render conversion; Render failure reason; Reconcile suites; Install module render; Bytes across the two library releases
May affect: internal/controller/health_test.go; internal/controller/render_memory_test.go; internal/controller/restore_missing_test.go; internal/controller/testhelpers_test.go; internal/controller/transformerregistration_identity_test.go; internal/reconcile/converted_test.go; internal/reconcile/panic_counters_test.go; internal/reconcile/withhold_test.go; internal/render/kernel_module_renderer_test.go; test/e2e/registry_auth_test.go; test/integration/controllermodule/helpers_test.go; test/integration/reconcile/backup_fixture_test.go; test/integration/reconcile/claims_test.go; test/integration/reconcile/concurrent_render_test.go; test/integration/reconcile/example_modules_test.go; test/integration/reconcile/foreground_prune_test.go; test/integration/reconcile/identity_change_test.go; test/integration/reconcile/kernel_module_renderer_test.go; test/integration/reconcile/kernel_package_renderer_test.go; test/integration/reconcile/ownership_apply_test.go; test/integration/reconcile/shrink_refusal_test.go; test/integration/reconcile/stale_pruning_test.go; test/integration/reconcile/state_recovery_test.go; test/integration/reconcile/status_tracking_test.go; test/integration/reconcile/suite_test.go
Depends on: none
Done when: `task check:commit` and `task dev:test` pass, `go vet -tags e2e ./test/e2e/...` passes, no Go file names `object.Resource`, `object.Resources`, `ToUnstructured`, `ExportDecode` or `ExportMarshal`, and the install manifest that `task controller-module:manifest` renders on the branch is equal, byte for byte, to the one it renders on the commit of `main` that the branch starts from.
Evidence: `evidence/01-manifest-bytes/README.md` (what fails on the new pin, why the bytes of a render stay the same, and what happens to the bot pull request); `evidence/01-manifest-bytes/sha256.txt` (the checksum of the install manifest on both library releases); `evidence/01-manifest-bytes/files-that-name-the-old-api.txt` (the files that change); `evidence/01-manifest-bytes/trial-patch.diff.txt` (the smallest change that built in the trial)
