# Decisions

The context tool printed this file from the log. Do not edit it: the next print writes it again.

## Least confident

### What does the condition look like on a core major refusal?

> Stalled=True with a Warning event, like every Platform refusal

**Doubt:** An operator may expect a softer state because the last good platform still serves renders.

### What is the condition message?

> The library error text with no controller prefix

**Doubt:** The library diagnostics page documents the prefix, so it must change after this.

### Which recheck does a core major refusal use?

> The existing classification: short recheck only when a typed registry failure is inside

**Doubt:** A transient cause inside a mismatch may hide the mismatch for a minute.

### Which commit type does the change take?

> fix, with no breaking mark

**Doubt:** A tool that matched BuildFailed after the bump sees a new reason, but no release ever shipped that state.

### Which text does the message hold?

> The Error() of the CoreMajorMismatchError that errors.As finds, so the kernel wrap and the controller prefix are both left out

**Doubt:** A long message with several modules after 'also' may be cut by tools that show only the first line.

## Changed in the build

### Correct the restart sentence again, with the drift-render interval?

- **Before:** Correct it everywhere
- **Now:** Correct it with the interval
- **Decided by:** owner

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| Is this fix part of an enhancement in the opm-enhancements store? | No enhancement: a fix under the tracking issue | owner |
| What is the name of the new Ready reason when the platform is on another core major? | CoreMajorMismatch | owner |
| How does this change relate to the open cascade pull request that bumps the library to 1.0.0-beta.15? | You merge 386 first, then this change builds on main | owner |
| Where does the Platform carry the catalog and the two core majors? | In the condition message only | owner |
| What does the condition look like on a core major refusal? | Stalled=True with a Warning event, like every Platform refusal | agent |
| What is the condition message? | The library error text with no controller prefix | agent |
| Which recheck does a core major refusal use? | The existing classification: short recheck only when a typed registry failure is inside | agent |
| Which commit type does the change take? | fix, with no breaking mark | agent |
| What does the moved library pin mean for the design? | Nothing changes: the move is the merge of PR 386 that the owner chose | agent |
| Past commit a42b45e4 has no scope in its title: keep it as it is? | Keep it as it is | owner |
| Past commit 9998bf16 has a body that restates the diff: keep it as it is? | Keep it as it is | owner |
| Keep the new CoreMajorMismatch paragraph and PlatformNotReady clause in docs/RENDERING.md? | Keep it, and add it to the plan's Docs list | owner |
| Keep the new CoreMajorMismatch sentence in the check step of the install page? | Keep it, and add it to the plan's Docs list | owner |
| Correct the restart sentence again, with the drift-render interval? | Correct it with the interval | owner |

### Is this fix part of an enhancement in the opm-enhancements store?

> No enhancement: a fix under the tracking issue

**Why:** 

**Not chosen:**

- Part of an enhancement: No enhancement covers core major checks today, so this needs a new entry for a small fix

---

### What is the name of the new Ready reason when the platform is on another core major?

> CoreMajorMismatch

**Why:** 

**Not chosen:**

- CatalogCoreMajorMismatch: Wrong when the platform module itself is on another major
- CoreMajorRefused: A new word beside the library's 'mismatch'

---

### How does this change relate to the open cascade pull request that bumps the library to 1.0.0-beta.15?

> You merge 386 first, then this change builds on main

**Why:** 

**Note:** merge it for me please. you are allowed

**Not chosen:**

- This change carries the bump, and 386 is closed: The bot may open the bump again; I have not checked how the cascade acts on a closed pull request

---

### Where does the Platform carry the catalog and the two core majors?

> In the condition message only

**Why:** 

**Not chosen:**

- Also in a new status field: A new public API field and more generated CRD data, for a case that an operator fixes once

---

### What does the condition look like on a core major refusal?

> Stalled=True with a Warning event, like every Platform refusal

**Why:** failReconcile already does this for BuildFailed and the inventory refusals; one path for all refusals.

---

### What is the condition message?

> The library error text with no controller prefix

**Why:** The reason already names the failure; the library text names the module, its version and both majors.

---

### Which recheck does a core major refusal use?

> The existing classification: short recheck only when a typed registry failure is inside

**Why:** Unwrap reaches the build error; a mismatch alone does not heal without an edit, which wakes the reconciler anyway.

---

### Which commit type does the change take?

> fix, with no breaking mark

**Why:** It fixes issue 379; Ready=False for a broken pair is the expected behaviour, not a break of a working contract.

---

### What does the moved library pin mean for the design?

> Nothing changes: the move is the merge of PR 386 that the owner chose

**Why:** The design already builds on main with the bump.

---

### Past commit a42b45e4 has no scope in its title: keep it as it is?

> Keep it as it is

**Why:** 

**Not chosen:**

- Stop: The finding stays open and blocks Ship

---

### Past commit 9998bf16 has a body that restates the diff: keep it as it is?

> Keep it as it is

**Why:** 

**Not chosen:**

- Stop: The finding stays open and blocks Ship

---

### Keep the new CoreMajorMismatch paragraph and PlatformNotReady clause in docs/RENDERING.md?

> Keep it, and add it to the plan's Docs list

**Why:** 

**Not chosen:**

- Remove it: The rendering note then misses a Platform reason

---

### Keep the new CoreMajorMismatch sentence in the check step of the install page?

> Keep it, and add it to the plan's Docs list

**Why:** 

**Not chosen:**

- Remove it: A reader who sees the reason at the check finds no word on it there

---

### Correct the restart sentence again, with the drift-render interval?

> Correct it with the interval

**Why:** 

**Not chosen:**

- Go back to each instance: Hides the window in which an unchanged instance still looks ready

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| A core major mismatch sets Ready False with reason CoreMajorMismatch | public-contract | kubectl users, the portal reason table and alerts match on the reason string. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Which parts does the change have? | Four parts: the refusal in the Platform reconciler, the reason in the status package and the API reason list, the specs, and the docs pages | agent |
| Does the CRD and controller module data change? | Yes: the reason list in the Platform type doc comment regenerates the CRD and the module's generated CRD data in the same PR | agent |
| Seam of the specs part | Not proven by a test: checked by openspec validate --strict | agent |
| Seam of the reason in the API list | Proven through the reconciler seam and checked by task controller-module:drift | agent |
| Test seam of the refusal: where do the tests of the CoreMajorMismatch refusal go? | Envtest specs on the failure path with a built error | owner |
| Gap check of the seam map | No gap: the envtest seam catches the critical reason and each owner answer that says what the code does (reason name, message only, last good kept) | agent |
| Which architecture answers of this run get a decision record? | None of these | owner |
| Which new terms go into the glossary? | Core major mismatch | owner |
| Design flaw in S2: where do the tests of the docs pages go, now that test/docs/install_page_test.go already tests the install page? | Through the existing install page test in test/docs | agent |
| Seam of the docs part | The install page through test/docs/install_page_test.go; the conditions page not proven by a test, checked by task docs:bundle:check | agent |

### Which parts does the change have?

> Four parts: the refusal in the Platform reconciler, the reason in the status package and the API reason list, the specs, and the docs pages

**Why:** The bump is on main already (cascade PR 386); what is left is the reason, its contract text and the docs that name the case.

---

### Does the CRD and controller module data change?

> Yes: the reason list in the Platform type doc comment regenerates the CRD and the module's generated CRD data in the same PR

**Why:** The repo rule allows a CRD change to regenerate modules/opm_controller in the same PR; a reason missing from the public list would be a hidden contract.

---

### Seam of the specs part

> Not proven by a test: checked by openspec validate --strict

**Why:** Spec text has no runtime behaviour.

---

### Seam of the reason in the API list

> Proven through the reconciler seam and checked by task controller-module:drift

**Why:** The constant is reached only through the reconciler; drift catches stale generated data.

---

### Test seam of the refusal: where do the tests of the CoreMajorMismatch refusal go?

> Envtest specs on the failure path with a built error

**Why:** 

**Not chosen:**

- Also a registry-backed spec with a catalog on another core major: Misses: nothing more, but needs a new fixture catalog on another core major in the test registry, and it skips when CUE_REGISTRY is not set

---

### Gap check of the seam map

> No gap: the envtest seam catches the critical reason and each owner answer that says what the code does (reason name, message only, last good kept)

**Why:** Each behaviour that the owner fixed is an assertion of the failure-path specs.

---

### Which architecture answers of this run get a decision record?

> None of these

**Note:** The owner gave no note.

**Not picked:**

- Refusal tests use a built error

---

### Which new terms go into the glossary?

> Core major mismatch

**Note:** The owner gave no note.

---

### Design flaw in S2: where do the tests of the docs pages go, now that test/docs/install_page_test.go already tests the install page?

> Through the existing install page test in test/docs

**Why:** The replaced seam was a choice of the agent; the existing test is the only seam that can hold the docs-bundle scenario.

**Not chosen:**

- Not proven by a test: Cannot be: the existing test fails on the new page

---

### Seam of the docs part

> The install page through test/docs/install_page_test.go; the conditions page not proven by a test, checked by task docs:bundle:check

**Why:** test/docs already holds the install page to the docs-bundle requirement; the conditions page has no such test.

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| Where does the error turn into a reason and a message? | A small function in internal/controller/platform_controller.go, platformBuildRefusal(err) (reason, message), called where AcquirePlatformFromDir fails | agent |
| Where is the reason constant? | CoreMajorMismatchReason = "CoreMajorMismatch" in internal/status/conditions.go, beside BuildFailedReason, with a one-line comment | agent |
| How is the public reason list updated? | The Ready doc comment of PlatformStatus.Conditions in api/v1alpha1/platform_types.go names CoreMajorMismatch; task dev:manifests regenerates the CRD and the controller module data | agent |
| Which library does the change use? | The library already pinned on main, v1.0.0-beta.15, package opm/errors; no version change and no new dependency | agent |
| Which text does the message hold? | The Error() of the CoreMajorMismatchError that errors.As finds, so the kernel wrap and the controller prefix are both left out | agent |

### Where does the error turn into a reason and a message?

> A small function in internal/controller/platform_controller.go, platformBuildRefusal(err) (reason, message), called where AcquirePlatformFromDir fails

**Why:** The kernel is a concrete type, so a pure function is the seam the envtest specs reach with a built error; it sits beside inventoryRefusal, which has the same shape.

---

### Where is the reason constant?

> CoreMajorMismatchReason = "CoreMajorMismatch" in internal/status/conditions.go, beside BuildFailedReason, with a one-line comment

**Why:** All Platform reasons live there.

---

### How is the public reason list updated?

> The Ready doc comment of PlatformStatus.Conditions in api/v1alpha1/platform_types.go names CoreMajorMismatch; task dev:manifests regenerates the CRD and the controller module data

**Why:** The repo forbids hand-edits of generated files.

---

### Which library does the change use?

> The library already pinned on main, v1.0.0-beta.15, package opm/errors; no version change and no new dependency

**Why:** The cascade PR moved the pin; no library check runs because this change changes no version.

---

### Which text does the message hold?

> The Error() of the CoreMajorMismatchError that errors.As finds, so the kernel wrap and the controller prefix are both left out

**Why:** The message then starts with 'catalog module' or 'platform module', as the library diagnostics page recognises it.

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | Two slices: S1 the refusal (constant, function, reconciler call, API comment, regenerated CRD and module data, envtest specs); S2 the docs (install page, controller-conditions page) | agent |

### How is the change cut into slices?

> Two slices: S1 the refusal (constant, function, reconciler call, API comment, regenerated CRD and module data, envtest specs); S2 the docs (install page, controller-conditions page)

**Why:** S1 crosses every code layer that the change touches; S2 is text that no test proves.
