# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### Which runtime name does the render carry, and so which managed-by label does every object get?

> The name of the opm cli, opm-cli, from the library's constant

**Doubt:** The label says that the opm cli manages objects that no cli rendered, and a later cli that changes its own runtime name leaves the kubectl manifest on the old one with nothing that reports it.

### Whose renderer runs in a recovery run of the release: the tag's or main's?

> The tag's, always

**Doubt:** A release tag of the install module that is cut before this change lands, such as 0.1.3 when its release pull request merges first, holds no renderer, so a recovery run for it after the merge fails at the render step.

### What replaces the opm cli as the reference for the manifest?

> A one-time byte compare kept as evidence, then lasting tests: a golden file for the form, and the suite's own render for the objects

**Doubt:** After the change nothing compares the manifest with what opm module build writes, so the two can drift apart when the cli changes its order or its YAML form.

### How is the render of a published version from the registry proven?

> By no test: the evidence run proved it once, and each release of the install module runs it

**Doubt:** The render of a published version runs for the first time in the next release of the install module, and a fault in that one call shows only there, as a release that stays a draft.

### Which YAML library writes the manifest?

> go.yaml.in/yaml/v3, which the repo already has at v3.0.5 as an indirect dependency and which becomes a direct one

**Doubt:** A library that becomes a direct dependency is a choice that the flow leaves to the owner, and this plan made it without the owner's word.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| What must the install manifest be after the change? | The same bytes that the opm cli writes today | agent |
| Which runtime name does the render carry, and so which managed-by label does every object get? | The name of the opm cli, opm-cli, from the library's constant | agent |
| Which steps stop using the pinned opm cli? | Only the two steps that render the install module: the cluster job of pull requests and the manifest step of the release | agent |
| Which type does the pull request title take? | ci, with the scope controller-module, which releases nothing | rule |

### What must the install manifest be after the change?

> The same bytes that the opm cli writes today

**Why:** Equal bytes can be proven now, on core 2, against the cli and against the published manifest of the last release. No user of the manifest sees a change, so nothing must release.

**Not chosen:**

- The same objects in a new form: A new form has no byte proof, and the published manifest changes at the next release of the install module for no gain.

---

### Which runtime name does the render carry, and so which managed-by label does every object get?

> The name of the opm cli, opm-cli, from the library's constant

**Why:** The published manifests carry opm-cli, and so do the objects that opm controller install writes. Any other name changes one label on all 22 objects of a manifest that users apply.

**Not chosen:**

- The name of the controller: The controller did not apply these objects, so the label would name a manager that owns none of them.
- A new name for the kubectl manifest: A new value is unknown to the library's list of managed-by values, and it changes the published manifest.

---

### Which steps stop using the pinned opm cli?

> Only the two steps that render the install module: the cluster job of pull requests and the manifest step of the release

**Why:** The owner asked for the manifest only. The render is the one step that fails when the cli and the module are on different core majors. The publish gates are the cli's own.

**Not chosen:**

- Every step that touches the install module, the version step and the publish included: It would build the publish and its gates a second time in this repo, against the rule that front ends call the kernel and nothing else.

---

### Which type does the pull request title take?

> ci, with the scope controller-module, which releases nothing

**Why:** The repo guide says that tooling under hack/controller-module is ci or build, never fix or feat. The change ships nothing to a consumer: the manifest keeps its bytes.

**Not chosen:**

- fix, which releases the controller: A release with no change for any user.

---

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| The install manifest is the module's render at its defaults | public-contract | The manifest is a published release asset that users apply to their clusters, and the change replaces the tool that renders it. | agent |
| The install manifest keeps one order and one form | public-contract | The order decides whether a kubectl apply of the published manifest works, and the managed-by label lands on every object in a user's cluster. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| What does the release render: the published version from the registry, or the directory of the tag? | The published version from the registry, as today; the pull request job renders the directory | agent |
| Whose renderer runs in a recovery run of the release: the tag's or main's? | The tag's, always | agent |
| Where does the render code live, and who calls it? | One Go package with a small command under hack/controller-module; both workflows call it with go run, and a task wraps it | agent |
| What replaces the opm cli as the reference for the manifest? | A one-time byte compare kept as evidence, then lasting tests: a golden file for the form, and the suite's own render for the objects | agent |
| How is the render of a published version from the registry proven? | By no test: the evidence run proved it once, and each release of the install module runs it | agent |

### What does the release render: the published version from the registry, or the directory of the tag?

> The published version from the registry, as today; the pull request job renders the directory

**Why:** The spec asks for the render of the published version, and that render proves that what the registry holds is what users install. No behaviour of the release changes.

**Not chosen:**

- The directory in both places: One mode less, but the manifest would no longer prove the published module, and a requirement of the release would change.

---

### Whose renderer runs in a recovery run of the release: the tag's or main's?

> The tag's, always

**Why:** The kernel and the module of one tree are on the same core major, and the tests of that tree prove the pair. Main's kernel on an older tag's module brings the failure across a core major back. A Go program also needs the Go module files of the tree it runs in.

**Not chosen:**

- Main's, as the release scripts are: A recovery run across the move to another core major fails, which is the failure this change removes.

---

### Where does the render code live, and who calls it?

> One Go package with a small command under hack/controller-module; both workflows call it with go run, and a task wraps it

**Why:** It is the smallest part that both workflows can run from a checked-out tree with nothing but Go. The folder is under the code owners of the release machinery, and the repo's test and lint runs cover it with no new wiring.

**Not chosen:**

- The helper of the integration suite grows into a shared package that the suite and the command use: It rewrites the helper under every spec of the suite, for a change that must stay small.
- A test that writes the manifest file: A release tool hidden in a test can skip in silence when the registry setting is missing.

---

### What replaces the opm cli as the reference for the manifest?

> A one-time byte compare kept as evidence, then lasting tests: a golden file for the form, and the suite's own render for the objects

**Why:** The compare proves the start. After it, the form is locked by a small golden file and the objects by the suite, which already holds the render against the kustomize build of config.

**Not chosen:**

- One check that still renders with the cli and compares: It keeps the cycle between the cli and the install module that the change removes.
- A committed copy of the whole manifest: It changes with every change of the module, and a pull request that changes the module may change nothing else.

---

### How is the render of a published version from the registry proven?

> By no test: the evidence run proved it once, and each release of the install module runs it

**Why:** The two sources differ in one call of the kernel. A failed render in a release leaves a draft and publishes nothing wrong.

**Not chosen:**

- A fixture module published for the test: A new fixture and its publish wiring for one call.
- The suite renders the last published version of the install module: It is red on main between the move to core 1 and the next release of the install module, because the published version is still on core 2.

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| Which YAML library writes the manifest? | go.yaml.in/yaml/v3, which the repo already has at v3.0.5 as an indirect dependency and which becomes a direct one | agent |
| What does the render command take? | Three options with defaults (the module directory, a published version, the values file); the instance name, the namespace and the runtime name are fixed inside | agent |
| What does the command write when the render fails? | Nothing on standard output, one message on standard error, exit code 1 | agent |
| Which changes of a pull request start the cluster job Install manifest on a fresh cluster? | The module, the tools under hack/controller-module, go.mod and go.sum, and the workflow file; the cli pin no longer | agent |

### Which YAML library writes the manifest?

> go.yaml.in/yaml/v3, which the repo already has at v3.0.5 as an indirect dependency and which becomes a direct one

**Why:** It gives the cli's bytes. No version changes and no module is added: one line of go.mod moves from the indirect block to the direct block.

**Not chosen:**

- sigs.k8s.io/yaml, which is a direct dependency already: Another indent and list form, so the bytes differ from every published manifest.

---

### What does the render command take?

> Three options with defaults (the module directory, a published version, the values file); the instance name, the namespace and the runtime name are fixed inside

**Why:** The spec fixes the name, the namespace and the defaults. A caller that cannot pass them cannot get them wrong.

**Not chosen:**

- Every input as an option, as opm module build has: A second general build command, and each workflow repeats the fixed values.

---

### What does the command write when the render fails?

> Nothing on standard output, one message on standard error, exit code 1

**Why:** The workflows send standard output into install.yaml. Half a manifest must never reach the upload.

**Not chosen:**

- The documents written so far: A cut manifest could pass the order check and be attached.

---

### Which changes of a pull request start the cluster job Install manifest on a fresh cluster?

> The module, the tools under hack/controller-module, go.mod and go.sum, and the workflow file; the cli pin no longer

**Why:** After the change the Go module files pin the kernel that renders, so a bump of library can change the manifest. The cli pin no longer reaches the render.

**Not chosen:**

- The same paths as today: A bump of library would change the manifest with no job that proves it, and a bump of the cli pin would start a job that it cannot affect.

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut? | Two slices: the renderer with its tests and its task, then the two workflows with their trigger paths | agent |

### How is the change cut?

> Two slices: the renderer with its tests and its task, then the two workflows with their trigger paths

**Why:** The first slice adds a tool that nothing calls yet and proves it against the suite. The second switches the callers. Each leaves main releasable.

**Not chosen:**

- One slice: A wrong workflow edit would hide beside a new Go package in one commit.
