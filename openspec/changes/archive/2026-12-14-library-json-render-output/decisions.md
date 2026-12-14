# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### What does a user of the controller see after the move?

> Nothing: the same applied objects, the same render digests and inventory, and the same condition reasons

**Doubt:** The message of a Stalled condition for an output that will not export changes its words, and a tool that matches the old words would miss it, although no real render reaches that failure.

### Does the render slot change its window now that a render result holds no CUE value?

> No: the slot keeps its window, and the conversion still drops the rendered objects from the result when it returns

**Doubt:** Library's approved plan says that the drop of the rendered objects goes in the controller, and the owner may want the slot to end at the render now that the result is small.

### What does the render result of the controller hold for the rendered objects?

> The field keeps its name, Resources, and holds the kernel's compiled objects as the kernel returned them

**Doubt:** A field named Resources that holds the kernel's compiled objects may confuse a reader who expects the removed resource type.

### Which reason does a failure of the export get, now that the export has no steps?

> Every error of the export is an apply failure named converting resources, with the component and the transformer; any other error of the conversion stays a render failure named computing render digest

**Doubt:** A nil entry in the list was a render failure and becomes an apply failure; nothing produces one today, but a later caller could.

### Which type does the code commit take, when one of its files is tooling under hack/controller-module?

> One code commit of the type fix(deps) that holds the pin, the three files under internal and the manifest renderer under hack

**Doubt:** The repo's rule on tooling under hack/controller-module says never fix, and the owner may read it as a rule with no exception.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| How does the controller move to the library release that breaks its build? | A hand-made pull request that moves the pin, the code and the tests together | owner |
| What does a user of the controller see after the move? | Nothing: the same applied objects, the same render digests and inventory, and the same condition reasons | agent |
| Does the render slot change its window now that a render result holds no CUE value? | No: the slot keeps its window, and the conversion still drops the rendered objects from the result when it returns | agent |

### How does the controller move to the library release that breaks its build?

> A hand-made pull request that moves the pin, the code and the tests together

**Why:** Plain pull requests, each with a plan review and a result review in this thread

**Not chosen:**

- Fix commits pushed onto the bot's branch deps/cascade: Production code would ride a bot pull request, which the cascade rules allow only for tests, fixtures and release-tool edits

---

### What does a user of the controller see after the move?

> Nothing: the same applied objects, the same render digests and inventory, and the same condition reasons

**Why:** The bytes of a render are equal on both releases, and the reasons of the two export failures stay RenderFailed and ApplyFailed.

**Not chosen:**

- A change that a user must act on, with a breaking mark in the title: No object, digest, inventory entry, flag or condition reason changes, and a breaking mark would also raise the minor of the install module for no reason

---

### Does the render slot change its window now that a render result holds no CUE value?

> No: the slot keeps its window, and the conversion still drops the rendered objects from the result when it returns

**Why:** The change is a move to a released library. A different slot window is a feature with its own measurement, and the drop still keeps the JSON of a render from living through apply.

**Not chosen:**

- Yes: the slot is given back when the render returns, and the drop of the rendered objects goes: It changes how many conversions run at once, which is a memory behaviour of its own; a pin move should not carry it, and no measurement of the new heap peak exists

---

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| A failure of the export is reported by the conversion | public-contract | The reason of the Stalled condition, RenderFailed or ApplyFailed, is read by users and by tools that watch the status. | agent |
| The render digest is computed from the exported JSON | public-contract | The digest is stored in the status and shared with the cli; a changed value makes every instance apply again after an upgrade. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Which parts of the controller does the move touch? | Five parts: the pin, the render result with its adapter, the conversion of a render for apply, the install manifest renderer, and the tests that build rendered objects by hand | agent |
| Where do the tests of the render adapter go? | The adapter function of the package internal/render, called with a kernel render result that the test builds | agent |
| Where do the tests of the conversion of a render go? | The conversion function of the package internal/reconcile, called with a render result that the test builds | agent |
| Where does the test of the reason of a failed render go? | The function of internal/reconcile that gives a render error its condition reason, called with the kernel's transform error | agent |
| Where do the tests go that a rendered set still applies, is recorded and reaches Ready? | The envtest suites of internal/controller and test/integration/reconcile, whose stub renderers hand a render result to the reconcilers | agent |
| Where do the tests of the install manifest renderer go? | The suite test/integration/controllermodule, which holds the renderer against its own render of the module, and the pull request job that applies the manifest to a fresh cluster | agent |
| What proves that a render gives the same bytes on both library releases? | Not proven by a test: one compare of the install manifest on both releases, repeated once on the branch | agent |

### Which parts of the controller does the move touch?

> Five parts: the pin, the render result with its adapter, the conversion of a render for apply, the install manifest renderer, and the tests that build rendered objects by hand

**Why:** These are the places that name a removed type, a removed function or the changed error, and no more.

**Not chosen:**

- The same parts plus a new package of the controller that wraps the kernel's compiled object: The controller must declare no type of its own for a rendered object, by its spec on the adoption of the library's Kubernetes tier

---

### Where do the tests of the render adapter go?

> The adapter function of the package internal/render, called with a kernel render result that the test builds

**Why:** The package tests the adapter at this function today, and no other seam reaches the refusal of duplicate identities without a registry.

---

### Where do the tests of the conversion of a render go?

> The conversion function of the package internal/reconcile, called with a render result that the test builds

**Why:** The package tests the conversion at this function today: the digest, the apply objects, the inventory entries, the drop and each failure with its reason and message.

---

### Where does the test of the reason of a failed render go?

> The function of internal/reconcile that gives a render error its condition reason, called with the kernel's transform error

**Why:** An output that will not export now fails the render itself. The package tests the reason of each kind of render error at this function today.

---

### Where do the tests go that a rendered set still applies, is recorded and reaches Ready?

> The envtest suites of internal/controller and test/integration/reconcile, whose stub renderers hand a render result to the reconcilers

**Why:** These suites prove apply, inventory, digests, the render slots and the drop of the rendered objects today. Only their builders of rendered objects change.

---

### Where do the tests of the install manifest renderer go?

> The suite test/integration/controllermodule, which holds the renderer against its own render of the module, and the pull request job that applies the manifest to a fresh cluster

**Why:** The suite and the job test the renderer today, and the job starts on a change of go.mod.

---

### What proves that a render gives the same bytes on both library releases?

> Not proven by a test: one compare of the install manifest on both releases, repeated once on the branch

**Why:** One test run cannot hold two versions of one Go module. The compare was made once and gave equal bytes, and the build repeats it on the branch.

**Not chosen:**

- A test that holds a recorded checksum of the install manifest: The checksum changes with every pin of the module and with every catalog release, so the test would fail for reasons that are not a fault

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| What does the render result of the controller hold for the rendered objects? | The field keeps its name, Resources, and holds the kernel's compiled objects as the kernel returned them | agent |
| How does a test show that a render result holds no CUE value? | A walk over the types that the result can reach, which fails on any type of the CUE SDK | agent |
| Which reason does a failure of the export get, now that the export has no steps? | Every error of the export is an apply failure named converting resources, with the component and the transformer; any other error of the conversion stays a render failure named computing render digest | agent |
| How do the tests build a rendered object? | Each test package keeps its CUE source text and builds a kernel compiled object from it in its helper, with the JSON that CUE exports | agent |
| Which command moves the library pin? | task -x deps:cascade, which runs go get and go mod tidy for library | rule |
| Which type does the code commit take, when one of its files is tooling under hack/controller-module? | One code commit of the type fix(deps) that holds the pin, the three files under internal and the manifest renderer under hack | agent |
| Does the new library version get a library check? | No: it is OPM's own module, named with the words that it was not checked | agent |

### What does the render result of the controller hold for the rendered objects?

> The field keeps its name, Resources, and holds the kernel's compiled objects as the kernel returned them

**Why:** The name still says what the list is for a reader of the controller, and the type says where it comes from.

**Not chosen:**

- The field is renamed to Compiled: Three more test files and every spec scenario that says resources change for a name only

---

### How does a test show that a render result holds no CUE value?

> A walk over the types that the result can reach, which fails on any type of the CUE SDK

**Why:** The walk reads the types themselves, as library's own test of its render result does.

**Not chosen:**

- A lint rule on the imports of internal/render: The renderer itself must import the CUE SDK to read the module version, so an import rule cannot tell the result from the renderer

---

### Which reason does a failure of the export get, now that the export has no steps?

> Every error of the export is an apply failure named converting resources, with the component and the transformer; any other error of the conversion stays a render failure named computing render digest

**Why:** It is what library's approved plan says for the controller, and it keeps the reason of the one failure that a decode can have.

**Not chosen:**

- A nil entry in the list stays a render failure, as it was at the old first step: The error carries no step to tell the cases apart, the kernel never returns a nil entry, and a second reason would need a compare of error text

---

### How do the tests build a rendered object?

> Each test package keeps its CUE source text and builds a kernel compiled object from it in its helper, with the JSON that CUE exports

**Why:** The JSON is then made by the same call that the kernel makes, and the objects of the tests stay as they are.

**Not chosen:**

- Each test writes the JSON of its object by hand: Every object of 24 test files would be written again by hand, which can change test data without anyone seeing it

---

### Which command moves the library pin?

> task -x deps:cascade, which runs go get and go mod tidy for library

**Why:** The repo's reference on the release cascade names this task for the pins of an upstream.

---

### Which type does the code commit take, when one of its files is tooling under hack/controller-module?

> One code commit of the type fix(deps) that holds the pin, the three files under internal and the manifest renderer under hack

**Why:** The tree must build at every commit. The squash releases the controller for the pin, which is the release that the rule on tooling wants to avoid only for a change of tooling alone.

**Not chosen:**

- A second commit of the type build for the manifest renderer: The renderer does not build on the old pin with the new call, nor on the new pin with the old one, so a commit of its own cannot pass the check

---

### Does the new library version get a library check?

> No: it is OPM's own module, named with the words that it was not checked

**Why:** The earlier moves of this repo to a new library release wrote the same, and the check is for a library from outside.

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | One slice: the tests first, then the pin and the code in one commit | agent |

### How is the change cut into slices?

> One slice: the tests first, then the pin and the code in one commit

**Why:** The tree builds only with every part moved, so no smaller piece leaves the tests green.

**Not chosen:**

- Two slices: the code first, then the comments and the rendering note: A slice of text alone makes no scenario true; the docs pass of the build works through the list of the design
