# Build report: library-json-render-output

Base: main

The local branch `main` of the build's checkout was behind `origin/main` (`f444669f`), so every range of the build used `origin/main`. The branch starts from `f444669f`, and it was not behind `origin/main` at the start of the build (`FRESH`).

The plan gate was recorded before this build, in `08938112`. The branch and the draft pull request open-platform-model/opm-controller#368 were pushed before this build too. The build pushed nothing.

## Slices and commits

| Slice | Commit | Title | Role |
| --- | --- | --- | --- |
| S1 | `c5ee4b5b` | `test(render): cover the kernel's JSON objects from render to apply` | tests commit |
| S1 | `68249826` | `test(render): cover the result type walk and stub renders lint-clean` | tests commit (lint correction) |
| S1 | `51513398` | `fix(deps): build the controller on library v1.0.0-beta.12` | code commit |

The docs commit: `03161102`, `docs(render): say that a render result holds the kernel's JSON`. It changed `docs/RENDERING.md`: the step before apply now reads the kernel's JSON objects (the words "become resources" are gone); the paragraph on `--max-concurrent-renders` says that the slot covers the conversion so that the JSON of a render does not live through apply, and no longer says that rendered values pin the build or where the heap peaks; the paragraph on `--render-timeout` names the conversion in place of the export; and the sentence before the table of measured figures says that the figures come from before the library gave rendered objects as JSON and are not measured again.

## Decisions of the build session

- **The red check ran on a scratch copy with the new pin.** The plan puts the pin move in the code commit, so the tests of the tests commit do not compile on the pin of that commit (`v1.0.0-beta.11`): `unknown field JSON in struct literal of type kernel.Compiled`. The session first ran `task -x deps:cascade` on a detached scratch worktree of the plan commit: it changed only the library line of `go.mod` and the two library lines of `go.sum`. The test writer copied the tests there and added compile-only stubs (a "not implemented" panic) to the four production files. The stubs stayed in the scratch worktree, which the session removed after the red check. The tests commit holds test files only.
- **What was red, and for which reason.** On the stubs: the adapter tests (`TestResultFromRender_PassesTheCompiledObjectOn`, `TestResultFromRender_AdaptsDistinctIdentities`) and the export-failure tests (`TestConvertRender_DecodeFailure`, the failure part of `TestConvertRender_DropsResources`) failed on the stub's "not implemented" panic. On the old code, at the old pin, the type walk failed on its assertions: `RenderResult.Resources has the type []*object.Resource, want []*kernel.Compiled` and `a render result reaches the CUE type cue.Value`. `go vet ./...` and `go vet -tags e2e ./test/e2e/...` passed on the stubs. The session ran these checks again itself before the tests commit.
- **The lint correction is a second tests commit.** At the code commit, `task check:commit` failed on two lint findings, both in test files of the first tests commit: `stditerators` (modernize) in `internal/render/render_result_types_test.go`, and `unparam` on the helper `compiledObject` of `test/integration/reconcile/suite_test.go`, whose transformer was always `kubernetes#simple`. A code writer may not change a test, so a fresh test writer corrected both: the type walk loops over `Type.Fields`, and the helper sets the transformer itself. No assertion and no expected value changed. The session ran no new red check for it, because the change keeps every assertion; the red evidence of the first tests commit stands.
- **The pin task ran with `CASCADE_ALLOW_DIRTY=1`.** `task -x deps:cascade` refuses a tree with an untracked file, and the change folder holds the untracked `.ledger.lock`. The code writer set the escape that the task offers. The run changed only `go.mod` (`v1.0.0-beta.11` to `v1.0.0-beta.12`) and the two library lines of `go.sum`.
- **The byte compare of the install manifest.** The session rendered the manifest with `task -s controller-module:manifest` and `CUE_REGISTRY='opmodel.dev=ghcr.io/open-platform-model,registry.cue.works'` on a detached worktree of `f444669f` (library `v1.0.0-beta.11`) and on the branch after the code commit (library `v1.0.0-beta.12`). Both are 2127 lines, `cmp` printed nothing, and both sha256 values are `d0cfccde45e6b2eb735e105dd12874f6a4da7b9b41c23efb5cb5e9b0f5f647f8`, the value of `evidence/01-manifest-bytes/sha256.txt`. The code writer made the same compare and got the same value.
- **The registry.** The build started no registry. The test command ran as written, on its default GHCR mapping, and the suite `test/integration/controllermodule` passed with `OPM_TEST_REGISTRY_FORCE=1` on that mapping.
- **The export-failure mapping.** Before: an `*object.ExportError` at the decode step gave `ApplyFailed`, step "converting resources", message `converting <resource> to unstructured: <cause>`; an `*object.ExportError` at the marshal step gave `RenderFailed`, step "computing render digest", message `render digest: <cause>`; any other error gave `RenderFailed`, step "computing render digest". After: every `*object.ExportError` (bytes that are not JSON, JSON that is not an object, a nil entry) gives `ApplyFailed`, step "converting resources", message `converting the object of component "<c>", transformer "<t>" to unstructured: <cause>`; any other error of the conversion gives `RenderFailed`, step "computing render digest". An output that CUE cannot export fails the render itself, with `RenderFailed`. The drop of the rendered objects after the export stays, and the render slot keeps its window, as the plan says.

## Assumptions of the writers

- Test writer. `convertRender` needed no stub, because it builds unchanged on the new pin, so the tests of its success path are guards (question: which stub is the least that builds). The component and the transformer are quoted with `%q` (question: the form of the message). The test of the reason function sits in `internal/reconcile/resolution_test.go`, where `classifyRenderError` is tested today, and builds the kernel's transform error by hand, because the library builds it in an internal function (question: where the test goes, and how it gets the error). A nil entry is a case of the decode-failure test (question: is a nil entry in scope). The type walk also refuses an interface type, because an interface can hold a CUE value (question: what the walk refuses). Content sensitivity has a new test for the name, the spec and a label beside the test of the managed-by label (question: how the scenario is tested).
- Code writer. `CASCADE_ALLOW_DIRTY=1` for the pin task (question: how the task runs beside the untracked ledger lock). The comments "convert exports a render result" and "its result is exported for apply" stay, because they still describe `object.Export` (question: do these comments change).
- Lint correction writer. The helpers named `compiledObject` in `internal/controller` and `internal/render` stay as they are: the linter did not flag them, and their callers pass different transformers (question: does the correction reach the other packages).
- Docs writer. The table of measured figures in `docs/RENDERING.md` stays, with a sentence that it predates the JSON form (question: remove or keep the table). The doc no longer says where the heap peaks (question: keep the claim). The prose says "read" and "conversion", as the new comments of `converted.go` do (question: keep the word "export").

## Points where the spec was too vague to test (test writer)

- No local copy: the declaration of the label keys `managed-by` and `uuid` has no test in this slice, and none existed before. The `pkg/core` part rests on the `depguard` rule of the lint config.
- Export failure keeps its reason: the test fixes the reason for the shape of the kernel's transform error, not that the kernel makes that error.
- Bytes across the two library releases: not testable, as the design says; the byte compare above covers it.
- `internal/reconcile/slot_conversion_test.go` still says "the export is where the heap peaks". It is a test file of no task, so it stays as it is.

## Guard tests

- `TestConvertRender_OneExport`: Digest and apply objects from one export.
- `TestConvertRender_EntriesFromTheOneExport` and `TestRenderResult_CarriesNoDecodedObject`: Inventory entries from the same export, and A compiled object reaches the result unchanged (no decode on the result).
- `TestClassifyRenderError_OutputThatWillNotExportIsARenderFailure`: Export failure keeps its reason.
- `TestConvertRender_RenderDigestIsOrderIndependent`: Order-independent.
- `TestConvertRender_RenderDigestFollowsContent` and `TestConvertRender_RenderDigestIgnoresTheRuntimeName`: Content sensitivity.
- The success part of `TestConvertRender_DropsResources`: A ModuleInstance reconcile drops the rendered resources, at the conversion.
- The envtest suites, whose assertions did not change and whose builders moved to `*kernel.Compiled` with JSON: `internal/controller` (`testhelpers_test.go`, `health_test.go`, `restore_missing_test.go`, `transformerregistration_identity_test.go`, `render_memory_test.go`, `render_slots_test.go`), `internal/reconcile/slot_conversion_test.go`, and the 14 files of `test/integration/reconcile`. They guard Conversion runs while the slot is held, A panicking render frees its slot, and the two scenarios on dropped rendered resources. Two kernel renderer specs now name the object by `u.GetName()` in a failure message, and `backup_fixture_test.go` reads `u.GetKind()` and `u.GetName()`; the expected values are the same. No break check ran for these guards: each is an existing test whose assertions did not change, as in the earlier moves of this repo.

## Bugs, fix slices and leads

- No bug was fixed or left, and no fix slice was added.
- No spec failed once and passed on a second run.
- A breach of the writers' rules: the first test writer made its first edit, to `internal/controller/testhelpers_test.go`, with a heredoc rewrite and not the Edit tool. It checked the diff and reports that it holds only the planned change. The file is part of the tests commit `c5ee4b5b`.

## Disputed tests

None.

## Base failures and checkout failures

None. Before the first slice, `task check:commit` exited 0 (`Totals: 62 passed, 0 failed (62 items)`) and `task dev:test` exited 0, every package ok.

## Checks that failed

- S1, code commit, first round: the check command (`task check:commit`, in its `dev:lint` part) failed on the two lint findings in test files above. Retried after the lint correction tests commit `68249826`: exit 0.
- No red check, test lock or test command failed.

## Checks of the slice

- Test lock against `68249826`: no test file differed.
- `task dev:test` at the code commit: exit 0, 20 packages ok.
- `task check:commit` at the code commit: exit 0, `Totals: 62 passed, 0 failed (62 items)`.
- The code writer: `task dev:fmt`, `task dev:vet` and `task dev:test` exit 0; `task dev:test:one TEST_PKG=./test/integration/controllermodule` with `OPM_TEST_REGISTRY_FORCE=1` exit 0; `go vet -tags e2e ./test/e2e/...` exit 0; no Go file names `object.Resource`, `object.Resources`, `ToUnstructured`, `ExportDecode` or `ExportMarshal`. The lint correction writer: `task dev:lint` exit 0, `0 issues.`
- After the docs commit: `task dev:test` exit 0 and `task check:commit` exit 0.
- The e2e suite needs Kind and did not run. It runs in CI on the pull request after the push.

## Stops of the build

None.

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules

Check command: `task check:commit`, exit 0 at the code commit (after one failure on lint findings in test files, retried after the correction tests commit) and at the docs commit.

### Answers

None.
