# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### Does the install module move in this change or in a pull request of its own, as the design of the stage says?

> In this change, in the same commit as the kernel

**Doubt:** The repo rule says that a pull request that changes the install module changes nothing else; here one squash commit releases both units, and the install module's release then waits for a cli that does not exist yet.

### What happens to the tests that need an older catalog or an older core?

> The skew specs and the generation-defect spec name catalog 4.9.0 as the older build and skip with that reason while the fixtures are on it; the acceptance spec of the old-catalog path goes with its requirements; the backup catalog fixture moves to core 1.2.0

**Doubt:** Until a catalog after 4.9.0 is released and pinned, four registry-backed specs do not run, so in this repo the kernel's skew refusal is proven only by a test on a made error value.

### Gap: no seam proves that the pinned cli renders the install module after the move. How is the gap closed?

> It stays open until the cli pin moves: the check Install manifest on a fresh cluster is red on each pull request that touches the module, and its first green run after the pin proves the render

**Doubt:** A red check on the pull request is against the bar that every check is green before a merge, so the owner must accept this one by name, or the order changes.

### How does each pin move, and in which order?

> Text first (the cascade key and the import lines), then the cue module commands in each module directory, the install module included, then the repo's cascade task with the hold removed, then the backup catalog's version and its claim, then the consumers through the seeded registry

**Doubt:** The last step of the order, the crossing of the four modulepackage files through the seeded local registry, did not run in the plan; a stand-in by hand took its place in the trial.

### In which order do the pull requests and the releases of the controller, its install module and the cli go?

> The partner change, the library release, this change, the controller release, the image pull request of the install module, the release of the install module (published to the registry, its manifest step fails and its release stays a draft), the move and the release of the cli, the cli pin in the controller, then a small workflow fix that lets a recovery run take the cli pin of main, and that run finishes the draft

**Doubt:** The order rests on two things that the plan could not run: a real publish of the install module on core 1 by the released cli (only its dry run passed), and the render path of a cli on core 1, which does not exist yet.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| Does the controller move its kernel and its catalog pin to core 1 in one change, right after library? | One change, right after library: the library beta on core 1, catalog 4.9.0 and the end of the hold of the catalog pin; the change stays small | owner |
| Is the change breaking for someone who runs the controller, and which title does it take? | Breaking, with the title feat!: and a note on what to change: the catalog of the Platform, the modules, and a registry mirror | agent |
| Does the install module move in this change or in a pull request of its own, as the design of the stage says? | In this change, in the same commit as the kernel | agent |
| What happens to the tests that need an older catalog or an older core? | The skew specs and the generation-defect spec name catalog 4.9.0 as the older build and skip with that reason while the fixtures are on it; the acceptance spec of the old-catalog path goes with its requirements; the backup catalog fixture moves to core 1.2.0 | agent |
| What does this change leave out? | The plain error for a wrong pairing of a tool and a catalog; the pull requests that come after it (the controller image in the install module, the release of the install module, the move of the cli, the cli pin); the test module of the release gate, which stays as text; the shared fixture script; the open pull requests of the release bot | agent |

### Does the controller move its kernel and its catalog pin to core 1 in one change, right after library?

> One change, right after library: the library beta on core 1, catalog 4.9.0 and the end of the hold of the catalog pin; the change stays small

**Why:** The owner's answers of 2026-12-13 in the thread of the V1 release: each tool moves its kernel and its catalog pin in one change; the controller and the cli move right after library; this change is urgent and must not grow; the plain error for a wrong pairing of a tool and a catalog is a change of its own in library

**Not chosen:**

- Two changes: the kernel first, the catalog pin later: A kernel on one core major does not render workloads with a catalog on the other, so the first change cannot end green
- Wait with the controller until the 1.0.0 releases: Every fresh install stays broken until then

---

### Is the change breaking for someone who runs the controller, and which title does it take?

> Breaking, with the title feat!: and a note on what to change: the catalog of the Platform, the modules, and a registry mirror

**Why:** The trial showed that a platform on core 1 does not build with a catalog on an old core 2 release, that a catalog on core 2 fails in the transformers, and that a module with no core major 1 in its dependency list fails when the kernel makes its instance. The CRDs, the flags and the values of the install module do not change

**Not chosen:**

- Not breaking, with the title fix(deps): as for every bump of library: After the upgrade every render fails on a cluster whose Platform names catalog 4.8.0 or whose modules hold only core 2, and no note would say so

---

### Does the install module move in this change or in a pull request of its own, as the design of the stage says?

> In this change, in the same commit as the kernel

**Why:** The suite renders the module from the tree with the kernel of the tree, on a platform at the module's own catalog pin. No state of the module renders under both kernels, so the module and the kernel are true only together

**Not chosen:**

- A pull request of its own, after this change: The suite that renders the module with the controller's kernel fails on main between the two: 33 of its 37 specs
- A pull request of its own, before this change: The same suite fails with the kernel still on core 2, and the released cli cannot build the module

---

### What happens to the tests that need an older catalog or an older core?

> The skew specs and the generation-defect spec name catalog 4.9.0 as the older build and skip with that reason while the fixtures are on it; the acceptance spec of the old-catalog path goes with its requirements; the backup catalog fixture moves to core 1.2.0

**Why:** Catalog 4.9.0 is the only catalog release on core 1, and core major 1 has no release before 1.2.0 that builds a catalog. The specs come back by themselves when the fixtures pin a catalog after 4.9.0

**Not chosen:**

- A dev build of the catalog on core 1 as the older build: A dev build is no permanent release, and nothing says that it stays in the registry
- A second published version of a test catalog as the older build: A fixture carries one new version in a pull request, so the change would need a pull request before it

---

### What does this change leave out?

> The plain error for a wrong pairing of a tool and a catalog; the pull requests that come after it (the controller image in the install module, the release of the install module, the move of the cli, the cli pin); the test module of the release gate, which stays as text; the shared fixture script; the open pull requests of the release bot

**Why:** The owner asked for a small, urgent change, and each later pull request is made by a bot or by the plan of another repo

**Not chosen:**

- Plan the later pull requests in this change too: Each move has its own plan by the design of the stage, and this change must not grow

---

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| The render on core 1 was compared with the render before the move | public-contract | The rendered objects are what a cluster receives from the controller, so a silent change of them at the move would change every workload. | agent |
| Kernel configured from existing inputs | public-contract | The core major that the controller resolves decides which catalog a Platform may name, which modules render, and what a registry mirror must hold. | agent |
| deps:cascade:module moves the module's catalog and core | public-contract | The pins of the install module are shipped: everyone who installs the module receives them, and on core 1 they need a tool on core 1. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Which parts does the change have? | Six parts: the kernel on core 1, the fixtures on core 1, the install module on core 1, the cascade task and its pin reports, the record of the move, and the docs | agent |
| Test seam of the kernel on core 1: where do its tests go? | Through the reconcilers and the renderers, in the repo's Go suites: envtest, the real registry for core and the opm catalog, and the seeded registry for the fixtures | agent |
| Test seam of the fixtures on core 1: where do their tests go? | Through the fixture script with the pinned cli: the publish gates as a dry run, the seed of the local registry, and the check of the consumers | agent |
| Test seam of the install module on core 1: where do its tests go? | Through the suite that renders the module with the controller's kernel and compares it with the kustomize install, and through the offline tests of its release gate | agent |
| Test seam of the cascade task and its pin reports: where do their tests go? | Through the commands task -x deps:cascade and task -x deps:cascade:module and the two pin report scripts, run by the repo's cascade suite | agent |
| Test seam of the docs: where do their tests go? | Not proven by a test: the docs build check runs, and verify reads the docs list | agent |
| Test seam of the record of the move: how is the equality with the render before the move proven? | Not proven by a lasting test: one comparison of five modules, kept in the change as the record and made again on the built branch | agent |
| Gap: no seam proves that the pinned cli renders the install module after the move. How is the gap closed? | It stays open until the cli pin moves: the check Install manifest on a fresh cluster is red on each pull request that touches the module, and its first green run after the pin proves the render | agent |

### Which parts does the change have?

> Six parts: the kernel on core 1, the fixtures on core 1, the install module on core 1, the cascade task and its pin reports, the record of the move, and the docs

**Why:** Each part has its own way to be tested, and each exists in the repo today

**Not chosen:**

- One part: the whole move: One seam cannot hold a Go suite, a publish script, a task and a record

---

### Test seam of the kernel on core 1: where do its tests go?

> Through the reconcilers and the renderers, in the repo's Go suites: envtest, the real registry for core and the opm catalog, and the seeded registry for the fixtures

**Why:** The suites exist, and the trial showed which of their tests the move makes false

**Not chosen:**

- Through the kernel's Go functions alone, with no reconciler: It proves library a second time and misses the controller's generated platform and its status

---

### Test seam of the fixtures on core 1: where do their tests go?

> Through the fixture script with the pinned cli: the publish gates as a dry run, the seed of the local registry, and the check of the consumers

**Why:** The pull request runs the same three commands, and the trial passed the gates for all eight fixtures with the released cli

**Not chosen:**

- Through cue vet alone: It misses the gates of the released cli, which decide whether a fixture can be published at all

---

### Test seam of the install module on core 1: where do its tests go?

> Through the suite that renders the module with the controller's kernel and compares it with the kustomize install, and through the offline tests of its release gate

**Why:** The suite passes with the module on core 1 in the trial, and it is the test that binds the module to the kernel

**Not chosen:**

- Through opm module build of the pinned cli: The pinned cli is on core 2 and cannot build the module until a cli on core 1 is released

---

### Test seam of the cascade task and its pin reports: where do their tests go?

> Through the commands task -x deps:cascade and task -x deps:cascade:module and the two pin report scripts, run by the repo's cascade suite

**Why:** The suite exists and its offline set passed in the trial with the planned files

**Not chosen:**

- Through the shell functions of the scripts: A caller knows the commands and the rows, and the functions may change

---

### Test seam of the docs: where do their tests go?

> Not proven by a test: the docs build check runs, and verify reads the docs list

**Why:** The change alters a readme and comments, and no doc of the site names a core version

**Not chosen:**

- A test that searches the docs for the old core path: The sentence on the beta line names the old path on purpose, so the search would need a list of exceptions

---

### Test seam of the record of the move: how is the equality with the render before the move proven?

> Not proven by a lasting test: one comparison of five modules, kept in the change as the record and made again on the built branch

**Why:** The question is asked once, at the move. The trial gave one sha256 for each of the five modules, equal before and after

**Not chosen:**

- A lasting test with the rendered objects as files in the repo: The files change with every catalog release, and the suite of the install module and the specs of the example modules already hold the shape of the render

---

### Gap: no seam proves that the pinned cli renders the install module after the move. How is the gap closed?

> It stays open until the cli pin moves: the check Install manifest on a fresh cluster is red on each pull request that touches the module, and its first green run after the pin proves the render

**Why:** The trial showed that every released cli fails to build a module that holds only core 1, and the suite with the controller's kernel proves the same render

**Not chosen:**

- Render the manifest with the controller's own kernel in the two workflows: It is a second front end for the render: new code in the release path, which this urgent change must not carry
- Hold the whole change until a cli on core 1 is released: A cli on core 1 needs an install module on core 1 in the registry first, so the change would never start

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| How does each pin move, and in which order? | Text first (the cascade key and the import lines), then the cue module commands in each module directory, the install module included, then the repo's cascade task with the hold removed, then the backup catalog's version and its claim, then the consumers through the seeded registry | agent |
| Which bytes do the cascade files get? | Only the core key changes: in cascade.sh, pins.sh, module-pins.sh, the suite and its two data files; lib.sh and the two class files keep their bytes | agent |
| Which values does the build need from outside, and what does it do without them? | Two values from the parent session: the released library version for the first slice, and the commit of the org workflow repo that holds the partner change for the last slice; a slice stops without its value | agent |
| What do the hold file and the frozen-pins file hold after the change? | The hold file goes. The frozen-pins file keeps the two test files, now with catalog 4.9.0 as their literal, and gains the test module of the release gate, whose pins stay as text on core 2 | agent |
| Which versions does the change release as, and what happens to the open pull requests? | One title, feat!: the controller releases as 1.0.0-beta.11 through its open release pull request, and the install module as 0.2.0 through its own, because a break raises the minor of a 0.x module; the change edits no file of either | agent |
| In which order do the pull requests and the releases of the controller, its install module and the cli go? | The partner change, the library release, this change, the controller release, the image pull request of the install module, the release of the install module (published to the registry, its manifest step fails and its release stays a draft), the move and the release of the cli, the cli pin in the controller, then a small workflow fix that lets a recovery run take the cli pin of main, and that run finishes the draft | agent |
| Which libraries change their version? | The Go module of library moves to the release that the parent session names, and golang.org/x/mod moves from v0.41.0 to v0.42.0 because that library release requires it; neither gets a sheet | agent |
| The spec says that the commit of the org workflows moves only through its own pull request. How does this change move it? | In this change, in the same squash commit as the cascade files, and the requirement gains that case | agent |
| The spec says that a missing prerequisite fails under the force flag of the registry tests. How do the specs that wait for a newer catalog skip? | They skip with the reason also under the flag, and the requirement gains that case: a published build that does not exist yet is no missing prerequisite of the machine | agent |
| Which docs change? | The readme of the fixtures (the backup catalog and its old-core test), the comment of the module tasks, and the reasons in the frozen-pins file; the sentence on the beta line keeps the old core path, because that line is still a prerelease line | agent |

### How does each pin move, and in which order?

> Text first (the cascade key and the import lines), then the cue module commands in each module directory, the install module included, then the repo's cascade task with the hold removed, then the backup catalog's version and its claim, then the consumers through the seeded registry

**Why:** The trial ran the order up to the consumers: the task exits 0 with no warning, a second run finds nothing, and the task of the install module finds nothing to move

**Not chosen:**

- Teach the cascade task to cross a core major, as library did: Every module file of this repo resolves with cue, so the task needs no new code for one crossing

---

### Which bytes do the cascade files get?

> Only the core key changes: in cascade.sh, pins.sh, module-pins.sh, the suite and its two data files; lib.sh and the two class files keep their bytes

**Why:** The task has one core key for both scopes, and the offline set of the suite passed with this edit

**Not chosen:**

- Two core keys: major 1 for the repo and major 2 for the install module: It is needed only if the install module stays on core 2, and then the hold cannot end

---

### Which values does the build need from outside, and what does it do without them?

> Two values from the parent session: the released library version for the first slice, and the commit of the org workflow repo that holds the partner change for the last slice; a slice stops without its value

**Why:** Library's move is built but not released, and the parent session owns both releases

**Not chosen:**

- Build the first slice on a replace line to the local library branch: A replace line names a folder of one machine and fails the release-pin gate, so the slice would not be what merges

---

### What do the hold file and the frozen-pins file hold after the change?

> The hold file goes. The frozen-pins file keeps the two test files, now with catalog 4.9.0 as their literal, and gains the test module of the release gate, whose pins stay as text on core 2

**Why:** The resolver accepted the planned file in the trial, and the offline test of the release gate passes with the test module as it is

**Not chosen:**

- Move the test module of the release gate to core 1 too: Nothing imports its deps, so cue mod tidy deletes them, and no pin is edited by hand

---

### Which versions does the change release as, and what happens to the open pull requests?

> One title, feat!: the controller releases as 1.0.0-beta.11 through its open release pull request, and the install module as 0.2.0 through its own, because a break raises the minor of a 0.x module; the change edits no file of either

**Why:** The squash commit carries one title for both units, and the bot pull request for the cli pin is already merged

**Not chosen:**

- Keep the install module at a patch release: An install module on core 1 needs a tool on core 1, which is a break for someone who takes it with an older tool

---

### In which order do the pull requests and the releases of the controller, its install module and the cli go?

> The partner change, the library release, this change, the controller release, the image pull request of the install module, the release of the install module (published to the registry, its manifest step fails and its release stays a draft), the move and the release of the cli, the cli pin in the controller, then a small workflow fix that lets a recovery run take the cli pin of main, and that run finishes the draft

**Why:** The cli on core 1 needs the install module on core 1 in the registry, and the manifest step of the install module needs a cli on core 1. The publish step works with the released cli, so the registry can hold the module before the cli moves

**Not chosen:**

- The same order with no workflow fix: that module version stays a draft, and the next module version is the first complete one: One module version stays without a public release and without its install manifest for good
- First change the two render steps of the workflows to the controller's own kernel, so that the install module releases with no wait: It is new render code in the release path, larger than this change may be

---

### Which libraries change their version?

> The Go module of library moves to the release that the parent session names, and golang.org/x/mod moves from v0.41.0 to v0.42.0 because that library release requires it; neither gets a sheet

**Why:** Library is OPM's own module, and the move of x/mod showed in the trial against the library branch

**Not chosen:**

- Hold golang.org/x/mod at v0.41.0: Go picks the highest version that any module requires, so a lower pin cannot stand

---

### The spec says that the commit of the org workflows moves only through its own pull request. How does this change move it?

> In this change, in the same squash commit as the cascade files, and the requirement gains that case

**Why:** The org workflow repo checks the recorded checksums against main, so the files and the pin are true only together, as in library's move

**Not chosen:**

- A pull request of its own, before this change: Main would then pin a commit that records cascade files which main does not hold yet, and the bot refuses to publish
- A pull request of its own, after this change: Main would hold cascade files that the pinned commit does not record, with the same refusal

---

### The spec says that a missing prerequisite fails under the force flag of the registry tests. How do the specs that wait for a newer catalog skip?

> They skip with the reason also under the flag, and the requirement gains that case: a published build that does not exist yet is no missing prerequisite of the machine

**Why:** The force flag guards against a registry that is not there, and here the registry is there and holds no older build

**Not chosen:**

- They fail under the flag until a newer catalog is released: The pull request tests would be red until the next catalog release

---

### Which docs change?

> The readme of the fixtures (the backup catalog and its old-core test), the comment of the module tasks, and the reasons in the frozen-pins file; the sentence on the beta line keeps the old core path, because that line is still a prerelease line

**Why:** A search of the live docs found the old core path only in those places

**Not chosen:**

- Also a page of the docs site on the upgrade: The repo rule puts the migration note in the pull request body, and a site page names no core or catalog version

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | Two slices: the controller builds on core 1 (the tracer: the library release, the cascade key, every fixture and the install module, the tests, the record made again, and the docs); the pin of the org workflows with the full cascade suite | agent |

### How is the change cut into slices?

> Two slices: the controller builds on core 1 (the tracer: the library release, the cascade key, every fixture and the install module, the tests, the record made again, and the docs); the pin of the org workflows with the full cascade suite

**Why:** The kernel, the fixtures and the install module are true only together; the docs hold no scenario, so they go with the tracer; the last slice waits for the commit of the org workflow repo

**Not chosen:**

- One slice: The pin of the org workflows waits for another value than the tracer
- The fixtures first, the kernel second: A fixture on core 1 fails with the kernel on core 2, so no smaller first slice ends green
