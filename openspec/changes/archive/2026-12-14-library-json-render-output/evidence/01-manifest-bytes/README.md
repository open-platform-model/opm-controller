# The controller on library 1.0.0-beta.12: what breaks, and what stays the same

A trial and a read, made on 2026-12-14. The trial ran on a plain copy of opm-controller at commit `f444669f3db50f323bbe2ce62a74ff9da960445b` (the head of `main` on that day), outside the repo. The library releases were read at their tags, `v1.0.0-beta.11` and `v1.0.0-beta.12`.

## The trial

1. The install manifest on the old pin. `go run ./hack/controller-module/manifest/cmd`, with `CUE_REGISTRY` mapping `opmodel.dev` to the public registry, on the tree as it is (library 1.0.0-beta.11). 22 objects, 2127 lines.
2. The pin. In the copy, `go get github.com/open-platform-model/library@v1.0.0-beta.12`, then `go mod tidy`. Only the library line of `go.mod` and its two lines of `go.sum` changed. This is the same diff as the bot pull request for this pin. The repo's task for the move is `task -x deps:cascade`, which runs these two commands.
3. The build on the new pin. `go build ./...` failed in three files: `build-errors-beta12.txt`. With those three changed, `internal/reconcile/converted.go` failed next, because it reads `ExportError.Step`, `ExportDecode` and `ExportError.Resource`. So four production files change.
4. The smallest change that builds: `trial-patch.diff.txt`. It is a trial, not the planned code.
5. The install manifest on the new pin, with the same command.

## The finding

- The two manifests are equal byte for byte (`cmp` printed nothing). Their checksums are in `sha256.txt`.
- 27 Go files name a removed type, a removed function or the compiled output: `files-that-name-the-old-api.txt`. Three of them are production code, and `internal/reconcile/converted.go` is the fourth production file (it names `object.Export` and `object.ExportError`, which stay, with a changed form). The other 24 are test files. Two of the 24 read `Compiled.Value` directly: `test/integration/controllermodule/helpers_test.go` and `test/e2e/registry_auth_test.go`.
- No production code reads `kernel.Compiled.Value`.

## What the two library releases do with one rendered object

Read in the library repo, in `opm/kernel/render_decode.go`, `opm/k8s/object/export.go` and `opm/k8s/inventory/render_digest.go` at both tags.

- In 1.0.0-beta.11 the JSON of an object is `Value.MarshalJSON()` of the value that the kernel read from the build, called inside `object.Export`. In 1.0.0-beta.12 it is the same call on the same value, made inside the kernel when it renders. So the bytes are the same.
- `RenderDigest` changed in a doc comment only. It reads the JSON of each exported object. Equal bytes give an equal render digest.
- The inventory entries are built from the decoded objects (`inventory.NewEntry`), which did not change.
- In 1.0.0-beta.12, `object.Export` only decodes. Its three failures are: bytes that are not JSON, JSON that is not an object, and a nil entry. Each is an `*object.ExportError` with the component and the transformer of the pair, and with no step. An output that CUE cannot export to JSON fails `Render` as a transform error of the pair, whose cause starts with "exporting output to JSON".
- In both releases the kernel refuses an output that is not concrete before it exports it. A real render therefore never reached the export failure of the old conversion, and it does not reach the new one.

## The bot pull request for the pin

Read in the org's `.github` repo at commit `7069e46`, in the scripts of the cascade publisher: when the branch `deps/cascade` has no diff against `main` any more, the publisher closes the pull request with the comment "No diff against `main` any more. Closed by the release cascade." and deletes the branch. The receiver runs on each upstream release, daily and by hand.

## The other change of this repo in build

`crds-cite-no-enhancement` changes comments in `api/v1alpha1`, the generated CRD files, the generated CUE data of the install module, `dist/install.yaml`, `cmd/main.go`, one sample, `AGENTS.md` and one spec (`comment-rule-check`). The files of this change are `go.mod`, `go.sum`, three files under `internal/`, one under `hack/`, 24 test files, `docs/RENDERING.md` and four other specs. No file is in both lists.
