# Decisions

The context tool printed this file from the log. Do not edit it: the next print writes it again.

## Least confident

### What is the signature and message of the Unknown helper?

> status.MarkModuleUnresolved(obj, reason, moduleRef) with message: module not confirmed: <ref>: the render did not succeed

**Doubt:** The words of the message may read oddly for a timeout, where the render did not end at all

### Which reason goes with each failed render path?

> PlatformNotReady, ResolutionFailed, the stalled render reason and RenderTimedOut, each as Ready gets it

**Doubt:** PlatformNotReady fails before the module is fetched, so Unknown there names a version that was never tried

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| What does ModuleResolved say after a failed render? | Unknown, with a message that names the version in the spec | owner |
| In what form does the ModuleResolved message name the module and its version? | The CUE form: the full version in place of the major | owner |
| Is ModuleResolved set to Unknown also on a first reconcile whose render fails, when no condition exists yet? | Yes, always after a failed render | agent |
| Which reason does ModuleResolved carry when it is Unknown after a failed render? | The same reason as Ready | owner |

### What does ModuleResolved say after a failed render?

> Unknown, with a message that names the version in the spec

**Why:** 

**Not chosen:**

- False, with the reason of the failure: Wrong when the module resolved and only the render failed
- The condition is removed: Tools that wait for the condition see it vanish

---

### In what form does the ModuleResolved message name the module and its version?

> The CUE form: the full version in place of the major

**Why:** 

**Not chosen:**

- Path and version apart: Not a form that any tool takes as one argument
- Keep the form of today: The double at sign stays, which the issue names as unclear

---

### Is ModuleResolved set to Unknown also on a first reconcile whose render fails, when no condition exists yet?

> Yes, always after a failed render

**Why:** The owner's answer says ModuleResolved names the spec version after a failed render; one rule for every failed render is simpler to read and to test

**Not chosen:**

- Only when a condition exists: Two behaviours for one failure

---

### Which reason does ModuleResolved carry when it is Unknown after a failed render?

> The same reason as Ready

**Why:** 

**Not chosen:**

- One new reason for every failure: A new public reason, and the cause is found only on Ready

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| A failed render sets ModuleResolved to Unknown | public-contract | kubectl users and tools that wait on conditions read ModuleResolved and its message | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Where does the Unknown state of ModuleResolved get set? | In classifyRenderError and the render timeout branch of ReconcileModuleInstance | agent |
| Which package holds the helpers that set ModuleResolved and form its module reference? | internal/status, beside MarkModuleResolved | agent |
| Seam: where do the tests of the ModuleResolved helpers go? | Unit tests of internal/status in conditions_test.go | agent |
| Seam: where do the tests of ModuleResolved after a failed render go? | Envtest specs of ReconcileModuleInstance in internal/controller, with stub renderers | agent |
| Seam: how are the conditions page and the specs proven? | Not proven by a test; checked by task docs:bundle:check and openspec validate --strict | agent |
| Gap check: is each owner answer and the critical behaviour caught by a seam? | Yes: the envtest seam catches Unknown, the Ready reason and the spec version; the status unit seam catches the CUE form | agent |

### Where does the Unknown state of ModuleResolved get set?

> In classifyRenderError and the render timeout branch of ReconcileModuleInstance

**Why:** Those are the only two paths where a render did not succeed, and both already know the Ready reason

**Not chosen:**

- In the deferred status commit, for every failed outcome: The commit no longer knows which failure was a render failure; an apply failure after a good render would also clear it

---

### Which package holds the helpers that set ModuleResolved and form its module reference?

> internal/status, beside MarkModuleResolved

**Why:** Constitution II puts condition helpers in internal/status; every other Mark helper lives there

---

### Seam: where do the tests of the ModuleResolved helpers go?

> Unit tests of internal/status in conditions_test.go

**Why:** The helpers are pure functions on a condition setter, tested there today

---

### Seam: where do the tests of ModuleResolved after a failed render go?

> Envtest specs of ReconcileModuleInstance in internal/controller, with stub renderers

**Why:** The repo tests reconcile outcomes there with stubRenderer, failOnRenderRenderer and stuckModuleRenderer; only that seam shows the patched condition after an earlier success

**Not chosen:**

- Unit tests of classifyRenderError: Misses the render timeout branch and the status patch

---

### Seam: how are the conditions page and the specs proven?

> Not proven by a test; checked by task docs:bundle:check and openspec validate --strict

**Why:** No test reads the rows of the diagnostics page, as in the earlier Platform change

---

### Gap check: is each owner answer and the critical behaviour caught by a seam?

> Yes: the envtest seam catches Unknown, the Ready reason and the spec version; the status unit seam catches the CUE form

**Why:** Each answer says what a condition holds, and both seams read the condition

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| How is the CUE form of the module reference built? | status.ModuleRef(path, version): cut a trailing @v<digits> major off the path, then join path, at sign and version | agent |
| What is the signature and message of the Unknown helper? | status.MarkModuleUnresolved(obj, reason, moduleRef) with message: module not confirmed: <ref>: the render did not succeed | agent |
| Which reason goes with each failed render path? | PlatformNotReady, ResolutionFailed, the stalled render reason and RenderTimedOut, each as Ready gets it | agent |
| What happens to the integration test that asserts no ModuleResolved on a failed first render? | It changes to assert Unknown with the Ready reason | agent |
| Which commit type does the pull request carry? | fix(controller) | agent |

### How is the CUE form of the module reference built?

> status.ModuleRef(path, version): cut a trailing @v<digits> major off the path, then join path, at sign and version

**Why:** One pure function that both the True and the Unknown message use

---

### What is the signature and message of the Unknown helper?

> status.MarkModuleUnresolved(obj, reason, moduleRef) with message: module not confirmed: <ref>: the render did not succeed

**Why:** The reason comes from the caller, as the owner chose the Ready reason; the message names the spec version and claims nothing about the fetch

---

### Which reason goes with each failed render path?

> PlatformNotReady, ResolutionFailed, the stalled render reason and RenderTimedOut, each as Ready gets it

**Why:** The owner chose the same reason as Ready

---

### What happens to the integration test that asserts no ModuleResolved on a failed first render?

> It changes to assert Unknown with the Ready reason

**Why:** The product decision sets Unknown after every failed render

---

### Which commit type does the pull request carry?

> fix(controller)

**Why:** A bug fix of a status condition; no field or CRD changes, so no breaking marker

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | S1 code: helpers, both failure paths and the CUE form; S2 docs: the conditions page row | agent |

### How is the change cut into slices?

> S1 code: helpers, both failure paths and the CUE form; S2 docs: the conditions page row

**Why:** The code is one small path through status and reconcile; the docs change only text
