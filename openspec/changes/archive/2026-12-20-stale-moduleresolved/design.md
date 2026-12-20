# Design

## Context

`ReconcileModuleInstance` calls `status.MarkModuleResolved` only after a render that succeeded. A render error goes to `classifyRenderError`, and a render timeout goes to its own branch. Neither touches `ModuleResolved`, so the condition keeps what the last success wrote: `True`, with the version of that success. On a first reconcile whose render fails, no `ModuleResolved` exists.

The render also fetches the module. Only a registry fetch failure that the library types is known as a fetch failure (`IsTransientFailure`). Every other failure can come from the fetch or from the render, and the controller cannot tell them apart.

## Goals / Non-Goals

**Goals:**

- After every failed render, `ModuleResolved` MUST be `Unknown`, with the reason of `Ready` and a message that names the version in the spec.
- The message MUST name the module in the CUE form, the full version in place of the major.

**Non-Goals:**

- The change MUST NOT add a status field or a reason constant.
- The change MUST NOT change how a render failure is classified for `Ready` and `Stalled`.

## Research & Decisions

The full record of the options and who chose them is in `decisions.md`.

### What ModuleResolved says after a failed render

**Context**: After a failed render the condition kept the `True` and the version of the last success, which is wrong when a later render fails.
**Explored**: Three options in the run's record: `Unknown` with a message that names the version in the spec; `False` with the reason of the failure; removal of the condition.
**Decision**: `Unknown`, with a message that names the version in the spec. The owner chose it.
**Rationale**: `False` is wrong when the module resolved and only the render failed. Removal makes the condition vanish for tools that wait for it.

### The form of the module reference in the message

**Context**: The message of `ModuleResolved` named path and version apart, with a double at sign that the issue calls unclear.
**Explored**: Three options: the CUE form (the full version in place of the major); path and version apart; the form of today.
**Decision**: The CUE form. The owner chose it. `status.ModuleRef(path, version)` cuts a trailing major (`v` and digits) off the path and joins path, at sign and version.
**Rationale**: No tool takes path and version apart as one argument, and the form of today keeps the double at sign. One pure function serves both the `True` and the `Unknown` message.

### The reason that ModuleResolved carries

**Context**: A failed render needs a reason on `ModuleResolved=Unknown`.
**Explored**: One new reason for every failure, or the same reason as `Ready`.
**Decision**: The same reason as `Ready`: `PlatformNotReady`, `ResolutionFailed`, the stalled render reason and `RenderTimedOut`. The owner chose it.
**Rationale**: A new reason is a new public reason, and the cause would be found only on `Ready`. The doubt on record: `PlatformNotReady` fails before the module is fetched, so `Unknown` there names a version that was never tried. The message claims nothing about the fetch, so it stays true.

### Unknown also on a first failed render

**Context**: On a first reconcile whose render fails, no `ModuleResolved` exists yet.
**Explored**: Set `Unknown` only when a condition exists, or after every failed render.
**Decision**: After every failed render. The agent chose it, on the owner's answer that the condition names the spec version after a failed render.
**Rationale**: Two behaviours for one failure are harder to read and to test.

### The wording of the Unknown message

**Context**: The `Unknown` state needs a message that is true on every failed path.
**Explored**: The run's record gives one message and one doubt: the words may read oddly for a timeout, where the render did not end at all.
**Decision**: `module not confirmed: <ref>: the render did not succeed`, set by `status.MarkModuleUnresolved(obj, reason, moduleRef)`.
**Rationale**: The reason comes from the caller, as the owner chose the reason of `Ready`. The message names the spec version and claims nothing about the fetch.

### Where the Unknown state is set

**Context**: Only two paths end in a render that did not succeed.
**Explored**: The deferred status commit for every failed outcome, or `classifyRenderError` and the render timeout branch.
**Decision**: `classifyRenderError` and the render timeout branch of `ReconcileModuleInstance`.
**Rationale**: Both already know the reason of `Ready`. The deferred commit no longer knows which failure was a render failure, and an apply failure after a good render would also clear the condition.

### Where the helpers live

**Context**: The change adds the helpers `ModuleRef` and `MarkModuleUnresolved`.
**Explored**: The record names `internal/status`, beside `MarkModuleResolved`.
**Decision**: `internal/status`.
**Rationale**: The constitution puts condition helpers in `internal/status`, and every other `Mark` helper lives there.

### How the seams are tested

**Context**: The change needs tests for the helpers and for the condition after a failed render.
**Explored**: Unit tests of `classifyRenderError`, against envtest specs of `ReconcileModuleInstance` with stub renderers.
**Decision**: Unit tests of `internal/status` for the helpers; envtest specs for the reconcile. The conditions page is checked by `task docs:bundle:check` and `openspec validate --strict`, not by a test.
**Rationale**: Unit tests of `classifyRenderError` miss the timeout branch and the status patch, and only envtest shows the patched condition after an earlier success. No test reads the rows of the diagnostics page.

### The integration test of a failed first render

**Context**: An integration test asserts that no `ModuleResolved` exists after a failed first render.
**Explored**: The record gives one option.
**Decision**: The test asserts `Unknown` with the reason of `Ready`.
**Rationale**: The product decision sets `Unknown` after every failed render.

## Reconcile phase impact

- Source, Apply, Prune: no change.
- Render: no change to the render itself.
- Status: each failed render path also sets `ModuleResolved=Unknown`.

```go
func classifyRenderError(mi *releasesv1alpha1.ModuleInstance, recorder events.EventRecorder, err error) (Outcome, string) {
	ref := status.ModuleRef(mi.Spec.Module.Path, mi.Spec.Module.Version)
	if errors.Is(err, render.ErrPlatformNotReady) {
		// event and Ready as today
		status.MarkModuleUnresolved(mi, status.PlatformNotReadyReason, ref)
		return FailedTransient, err.Error()
	}
	// the same for ResolutionFailed and for the stalled reason
}

// In the render timeout branch of ReconcileModuleInstance:
status.MarkRenderTimedOut(&mi, "%s", msg)
status.MarkModuleUnresolved(&mi, status.RenderTimedOutReason, status.ModuleRef(mi.Spec.Module.Path, mi.Spec.Module.Version))

// After a render that succeeded:
status.MarkModuleResolved(&mi, status.ModuleRef(mi.Spec.Module.Path, mi.Spec.Module.Version))
```

The timeout branch reads `mi.Spec`, never the render's outputs, so it keeps the rule that a caller does not read what a timed-out render writes.

## Risks / Trade-offs

- `PlatformNotReady` fails before the module is fetched. `Unknown` there names a version that was never tried. The message says only that the render did not succeed, so it stays true.
- Tools that waited for `ModuleResolved=True` after a failed upgrade now see `Unknown`. That is the fix: `True` with an old version was wrong.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| The ModuleResolved helpers | Unit tests of `internal/status` in `conditions_test.go` | The CUE form of the reference, with and without a major; `Unknown` with the given reason and the reference in the message; no other condition touched | Where the reconciler calls them | none |
| ModuleResolved after a render | Envtest specs of `ReconcileModuleInstance` in `internal/controller`, with stub renderers | `Unknown` with the reason of `Ready` after a failed render, after an earlier success and on a first reconcile; `RenderTimedOut` on a timeout; `True` in the CUE form after a success | That the real kernel fails in the same way (the library tests cover it) | Kubernetes API: envtest. Kernel: not reached, stub renderers |
| The conditions page | Not proven by a test | Checked by `task docs:bundle:check` | No test reads the rows of the diagnostics page; the bundle check builds and lints it | none |

## Interface sheet

Settled at Program design.

### The ModuleResolved helpers

- Names a caller uses: `status.ModuleRef(path, version string) string`; `status.MarkModuleResolved(obj conditions.Setter, moduleRef string)` (unchanged); `status.MarkModuleUnresolved(obj conditions.Setter, reason, moduleRef string)`.
- Inputs and results: `ModuleRef` cuts a trailing `@v<digits>` off the path and joins path, `@` and version: `opmodel.dev/modules/hello@v1` and `v1.0.6` give `opmodel.dev/modules/hello@v1.0.6`. `MarkModuleUnresolved` sets `ModuleResolved=Unknown` with the reason and the message `module not confirmed: <ref>: the render did not succeed`.
- Errors: none.
- Hides: how the major is found in the path.

### ModuleResolved after a render

- Names a caller uses: the `ModuleResolved` condition of a ModuleInstance.
- Inputs and results: a failed render gives `Unknown` with the reason of `Ready` (`PlatformNotReady`, `ResolutionFailed`, a stalled render reason or `RenderTimedOut`) and the version of `spec.module.version`. A render that succeeds gives `True` with `module resolved: <ref>`.
- Errors: none of its own.
- Hides: which branch of the reconcile set the condition.

## Libraries

Settled at Program design.

none

## Docs

Settled at Slices and tests.

### New

- An operator learns that `ModuleResolved` is `Unknown` after a failed render, with the reason of `Ready` and the version in the spec. `docs/site/diagnostics/controller-conditions.md` gets a row.

### Changed

- The message of `ModuleResolved=True` names the module in the CUE form, and the controller no longer leaves the condition `True` after a failure. Search for `ModuleResolved` in `docs/site/diagnostics/controller-conditions.md` and in `docs/`.

### Retired

none

### Removed

none

## Slices

### S1: ModuleResolved is Unknown after a failed render
Delivers: A path that ends in its major; A path with no major; Unknown after True; A failed render after an upgrade; A failed first render; A render timeout; A render that succeeds
Seam: The ModuleResolved helpers; ModuleResolved after a render
May affect: internal/status/conditions_test.go, internal/controller/moduleinstance_reconcile_test.go, internal/controller/render_slots_test.go, test/integration/reconcile/reconcile_test.go
Depends on: none
Done when: an envtest spec that fails the render of an instance after a success sees `ModuleResolved=Unknown` with the reason of `Ready` and the spec version in the CUE form.
Evidence: none

### S2: Describe ModuleResolved in the docs
Delivers: none
Seam: The conditions page
May affect: none
Depends on: S1
Done when: the conditions page has a row for `ModuleResolved` `Unknown`, the `True` row names the CUE form, and `task docs:bundle:check` passes.
Evidence: none
