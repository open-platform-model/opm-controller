# Design

## Context

Library `v1.0.0-beta.15` is pinned on `main`. Its `Kernel.AcquirePlatformFromDir` returns `*errors.CoreMajorMismatchError` (package `opm/errors`) and no platform when the platform module, or the catalog of an enabled `#registry` entry, imports `opmodel.dev/core` at another major than the kernel. When the platform package does not build, the error holds the build error as `Cause`, and `Unwrap` returns it.

The `PlatformReconciler` calls `AcquirePlatformFromDir` and sends every error to `failReconcile` with reason `BuildFailed` and the prefix `building platform module: `. `failReconcile` sets `Stalled=True`, emits a Warning event on a change of the condition, picks the recheck interval from `isTransientFailure`, and leaves the store as it is. So the last good platform stays in use while the controller runs. The store is in memory, so after a restart no platform is held until a generation builds.

## Goals / Non-Goals

**Goals:**

- The Platform MUST report a reason of its own, `CoreMajorMismatch`, for a platform that the kernel refuses for its core major.
- The message MUST name the module, its version and both core majors, and MUST NOT carry a controller prefix.
- The refusal SHALL take the same path as every other Platform refusal: `Stalled=True`, a Warning event, the store kept.

**Non-Goals:**

- The change MUST NOT add a status field for the modules or the majors. The message carries them.
- The change MUST NOT change the detection, which the library owns and tests.
- The change MUST NOT change ModuleInstance or ModulePackage reasons.

## Research & Decisions

The full log of each decision, with its options and who decided, is in `decisions.md`.

### The reason of a core major refusal
**Context**: The Platform reported Ready=True Generated when its catalog was on another core major. Library v1.0.0-beta.15 now refuses such a platform with `*errors.CoreMajorMismatchError`.
**Explored**: The names `CoreMajorMismatch`, `CatalogCoreMajorMismatch` (wrong when the platform module itself is on another major) and `CoreMajorRefused` (a new word beside the library's "mismatch"); the majors in the condition message only, or also in a new status field.
**Decision**: A reason of its own, `CoreMajorMismatch`, with the modules and the majors in the condition message only.
**Rationale**: An operator and a portal can tell the refusal from a build failure by the reason alone, and the message already names the catalog and both majors.

### Where the refusal is tested
**Context**: A real catalog on core 2 needs a registry in the envtest suite.
**Explored**: Where the seam of the refusal lies: the library detects the mismatch, and the controller routes the error to a reason.
**Decision**: Envtest specs on the failure path with a built error.
**Rationale**: The library owns and tests the detection; the controller owns only the routing of the error.

### What a restart shows
**Context**: The install page must say what an operator sees after a controller restart while the Platform is refused.
**Explored**: The render skip in `internal/reconcile/inputs.go` and `docs/RENDERING.md`.
**Decision**: An instance reports `PlatformNotReady` at its next render: when its inputs change, or on the first reconcile after `--drift-render-interval` has passed. With unchanged inputs the wait is at most `--drift-render-interval` and `--instance-reconcile-interval` together.
**Rationale**: The skip lasts only until the interval since the last render has passed.

## Reconcile phase impact

- Source, Render, Apply, Prune: no change.
- Status: the build step of the Platform reconcile picks the reason from the error.

```go
p, err := r.Kernel.AcquirePlatformFromDir(ctx, dir)
if err != nil {
	reason, msg := platformBuildRefusal(err)
	return r.failReconcile(ctx, patcher, &plat, reason, err, msg)
}

// platformBuildRefusal maps a failed platform build to its Ready reason and
// message.
func platformBuildRefusal(err error) (string, string) {
	var mismatch *opmerrors.CoreMajorMismatchError
	if errors.As(err, &mismatch) {
		return status.CoreMajorMismatchReason, mismatch.Error()
	}
	return status.BuildFailedReason, fmt.Sprintf("building platform module: %v", err)
}
```

`failReconcile` still gets the whole error, so a typed registry failure inside the cause keeps the short recheck.

## Risks / Trade-offs

- A message with several modules is long. Tools that show one line may cut it. The first module and both majors come first.
- The library diagnostics page says that the controller reports `BuildFailed` with a prefix. It needs a follow-up in the library after this change ships.
- After a controller restart, no last good platform exists until the Platform builds. An instance reports `PlatformNotReady` at its next render: when its inputs change, or on the first reconcile after `--drift-render-interval` (default `30m`) has passed since its last render. A skipped instance requeues on `--instance-reconcile-interval` (default `10m`, plus up to 10 percent), so the wait is at most the two intervals together, and with that interval at `0` only another trigger renders it. Until then an unchanged instance skips its render, because `status.packageIdentity` survives. The install page says so.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| The refusal in the Platform reconciler | Envtest specs of the Platform failure path in `internal/controller`, with a built `CoreMajorMismatchError` | The reason, the message without prefix, `Stalled=True`, the Warning event, the kept store record, `BuildFailed` for any other error | That the real kernel returns this error for a real catalog (the library tests cover it) | Kubernetes API: envtest. Kernel: not reached, the error is built |
| The reason in the API list | Proven through The refusal in the Platform reconciler; `task controller-module:drift` checks the generated data | A stale CRD or stale module data | The words of the doc comment | none |
| The specs | Not proven by a test | Checked by `openspec validate --strict` | Spec text has no runtime behaviour | none |
| The install page | `test/docs/install_page_test.go`, run by `task dev:test` | The install page names `CoreMajorMismatch` for a catalog on another core major and no longer says `Generated`, `RenderFailed` or `BuildFailed` for it | The wording beyond the words the test reads | none |
| The conditions page | Not proven by a test | Checked by `task docs:bundle:check` | No test reads the rows of the diagnostics page; the bundle check builds and lints it | none |

## Interface sheet

Settled at Program design.

### The refusal in the Platform reconciler

- Names a caller uses: `platformBuildRefusal(err error) (reason string, message string)` in package `controller`; the constant `status.CoreMajorMismatchReason` (`"CoreMajorMismatch"`); the Platform `Ready` condition.
- Inputs and results: an error that holds a `*errors.CoreMajorMismatchError` (directly or wrapped) gives `CoreMajorMismatch` and the `Error()` text of that error. Any other error gives `BuildFailed` and `building platform module: <error>`.
- Errors: none of its own. The Platform carries `Ready=False`, `Stalled=True` with the reason, and a Warning event with the reason when the condition changes.
- Hides: how the kernel finds the core imports, and the kernel's own wrap text.

## Libraries

Settled at Program design.

none

## Docs

Settled at Slices and tests.

### New

- An operator learns the reason `CoreMajorMismatch`: what it means and how to fix it. `docs/site/diagnostics/controller-conditions.md` gets a row.

### Changed

- A catalog on another core major gives `READY` `False` with reason `CoreMajorMismatch`, not `True` `Generated`. Search for `Generated`, `RenderFailed` and `core 2` in `docs/site/start/install-the-controller.md`.
- During a move from the core 2 line, after the controller upgrade, the Platform reports `CoreMajorMismatch` and instances report `PlatformNotReady` until the Platform is moved. Search for `RenderFailed` in the same page.
- The `BuildFailed` row no longer covers a core major refusal. Search for `BuildFailed` in `docs/site/diagnostics/controller-conditions.md`.
- The rendering note says that a platform on another core major is refused with `CoreMajorMismatch`, not `BuildFailed`, and the `PlatformNotReady` row names that refusal. Search for `CoreMajorMismatch` in `docs/RENDERING.md`.
- The check step names `CoreMajorMismatch` beside the other reasons of a Platform that is not ready. Search for `CoreMajorMismatch` in the check step of `docs/site/start/install-the-controller.md`.
- After a restart of the controller, an instance reports `PlatformNotReady` when its inputs change or once `--drift-render-interval` has passed. Search for `restart` in `docs/site/start/install-the-controller.md` and `docs/site/diagnostics/controller-conditions.md`.

### Retired

none

### Removed

none

## Slices

### S1: Refuse a core major mismatch with its own reason
Delivers: A catalog on another core major is refused with its own reason; A refusal of a platform that does not build keeps the reason; The last good platform stays in use after a core major refusal; Another build failure keeps BuildFailed
Seam: The refusal in the Platform reconciler; The reason in the API list
May affect: internal/controller/platform_failure_test.go, internal/controller/platform_controller_test.go, api/v1alpha1/citation_test.go
Depends on: none
Done when: an envtest spec that feeds a built `CoreMajorMismatchError` to the Platform failure path sees `Ready=False`, `Stalled=True`, reason `CoreMajorMismatch`, the error text as the message, a Warning event and the earlier store record.
Evidence: none

### S2: Describe CoreMajorMismatch in the docs
Delivers: A catalog on another core major; A restart of the controller after a core major refusal
Seam: The install page; The conditions page
May affect: test/docs/install_page_test.go
Depends on: S1
Done when: the install page test holds the page to `CoreMajorMismatch` for a catalog on another core major, and `task docs:bundle:check` passes.
Evidence: none
