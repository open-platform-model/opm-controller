# Design

## Context

The docs bundle of this repo holds the authored pages under `docs/site/` and the generated
resource reference. docs-kit's `opm-docs` builds it, at the release that `.opm-docs-version` and
four `publish.yml@` refs pin: 0.7.1 today. A push to `main` publishes the bundle as `edge`, a
controller release publishes it for that release, and a release of the controller module
publishes nothing.

The install page is the only page that names versions. Its controller version sits in two
release-please blocks, the page is an extra file of the release config, and a test in
`internal/version` holds the blocks to the `Version` constant. Its other versions are written by
hand: the module tag `opm_controller-v0.1.0`, the forms `0.2.0` and `v0`, the sample `4.Y.Z`.

docs-kit 0.12.0 adds version placeholders. A page writes `{{opm:<name>.version}}`; the names are
`cli`, `core`, `library`, `opm-controller`, `opm-controller-module` and `catalog-opm`. The lint of
`opm-docs` refuses another name. The site's `opm-docs pull` fills each placeholder by a plain text
replace, from the bundles of the site version, and stops on a placeholder that is left. A bundle
name takes the version of that project's bundle. The name `opm-controller-module` takes the
`units` record of a bundle, which a repo declares in `docs-kit.cue` and `opm-docs build` reads
from the release manifest.

The site shows, for a site version, the controller bundle of the release that the cli pins. The
cli pins a module release, and that module deploys one controller release.

## Goals / Non-Goals

**Goals:**

- The install page names the controller release, the module release and the catalog build through
  placeholders, and no release tool rewrites a site page.
- The bundle of a controller release names a module release that deploys that controller.
- The page has the text that the owner chose: every step in shorter words.
- The page is true on the day of the stable release: its wording, what a wrong pair of controller
  and catalog shows, and the order of a move from the core 2 line.
- The page explains the released value `registryAuth.secretName`, and the change of that feature
  is archived.

**Non-Goals:**

- A page of its own for the move from the core 2 line. The owner turned it down.
- New words for any other page. The owner keeps the rewrite of the other docs.
- New sample outputs. They need a run on a cluster.
- A note in a release. This change releases nothing.
- Any change to the controller, its API types or the controller module.

## Research & Decisions

### The docs-kit release

**Context**: The placeholders, the units and the unit refresh came with docs-kit 0.12.0. docs-kit released 0.13.0 on 2026-12-17, while this plan was written.
**Explored**: The tree of docs-kit at the tags `v0.12.0` and `v0.13.0`, and a trial with each released binary on a clone of this repo. The first trial ran with 0.12.0. After the owner's answer, the trial ran again with 0.13.0: the pin check, the lint, the build with the unit record, the refusal of an unknown placeholder name, a unit refresh of a published release, the wiring check and the workflow scan. Every result equals that of 0.12.0. `publish.yml` is the same file at both tags. See `evidence/01-docs-tool-trial/README.md`.
**Decision**: Pin 0.13.0. The owner chose it on 2026-12-17.
**Rationale**: It is the newest release, and the site moves to the same release. It holds every part that this repo runs: the lint of the names, the record of the unit and a unit refresh of a published release. Its feature changes only the site's pull. It also carries a dependency fix that 0.12.0 lacks.

### The page text that the owner chose

**Context**: The owner reviewed a shorter text of the whole install page in October 2026. It rewrites every step in fewer words and holds the step for a private registry. The first plan took only that step. On 2026-12-17 the owner chose the whole text, because it reads better.
**Explored**: The text against today's page, the history of the page since the text was written, and a few points of the source. See `evidence/02-owner-page/README.md`. Since the text was written, the page on `main` changed only in its version numbers and in one sentence of step 3, on the catalog build that the controller needs.
**Decision**: The page is the owner's text, word for word, with three kinds of change: the site placeholders in place of the versions that the text asked the reader to fill in, two corrected facts, and the parts that this change adds. Where the text only says less than today's page, it stays as the owner chose it.
**Rationale**: The owner chose the text. A change to it needs a reason that the owner can check: a version that the site now fills, a fact that is no longer true, or a part that the owner asked for.

### The unit and its refresh

**Context**: A bundle records the unit when it is built. The module that deploys a controller release is released after that controller, so the bundle of a controller release first records the module release before it.
**Explored**: docs-kit's `publish.yml`, the same file at `v0.12.0` and `v0.13.0`, has the input `refresh-units` for the mode `revision`: it builds the next revision of a release with the units read from `main` and nothing else changed. The trial built such a revision locally for `v1.0.0-beta.13`, with each of the two releases of the tool: version `1.0.0-beta.13`, revision 1, the unit at `0.2.2`, the page of the tag unchanged.
**Decision**: A job of the release run calls `publish.yml` in that mode after the module release is public, for the controller release that the module deploys.
**Rationale**: The page shows the controller version and the module version side by side, so the module version of a bundle must be one that deploys that controller. Only the module says which controller it deploys, in its controller package.

### What a wrong pair of controller and catalog shows

**Context**: Step 3 of the page says that an older catalog build gives `BuildFailed` or an output that is not concrete.
**Explored**: The public issue open-platform-model/opm-controller#382 records a rehearsal on a throwaway kind cluster, with the controller 1.0.0-beta.10 and 1.0.0-beta.13 and the catalog 4.8.0 and 4.9.0. The Platform reported `Generated` in all four mixes. Under the controller on core 1, an instance of a module on core 2 reported `RenderFailed`. Both orders of the move worked, and controller first was the better one. The source agrees: a failed render returns before the plan, the apply and the prune of an instance (`internal/reconcile/moduleinstance.go`).
**Decision**: The page names the two reasons, `Generated` and `RenderFailed`, and no message text.
**Rationale**: The reasons are names of the API. The message texts are the library's and differ between two betas. One mix was not seen on a cluster: the controller on core 1, an older catalog and a module on core 1. The library names the catalog in the cause of that failed render; a later run on a cluster reads the instance reason.

### The change of the registry login

**Context**: `add-registry-auth` is active on `main`. Its tasks show the first section ticked and four sections open.
**Explored**: The commits on `main`. The first four sections merged: the proof of a login and of the pull after a refused pull, the module value with its README, the render tests, and the e2e test. The value is in every module release from 0.1.2 on, and the cli pins 0.2.2. Only the docs section is open. Its spec deltas were never brought into the main specs. A dry archive on a clone adds six requirements to `controller-module` and creates `controller-registry-credentials` with four; the strict check then fails on one thing, the placeholder Purpose of the new spec.
**Decision**: This change writes the docs section, ticks the boxes whose work merged, archives the change and writes the Purpose.
**Rationale**: The archive is bookkeeping plus one authored sentence. No code and no test of the feature changes.

### What merges first

**Context**: The site's `opm-docs` must never be older than that of a repo whose bundle it pulls: an older tool refuses a bundle that records `units`. The site pins 0.11.0 today. The site also builds every `main` together from the `edge` bundles, and `opm-docs` 0.12.0 stops that pull on a placeholder of a bundle name, because the version of an edge bundle is the word `edge`.
**Explored**: docs-kit's order rule, the site's pin and pull config, and docs-kit 0.13.0, which fills such a placeholder with the word `edge`. It was released on 2026-12-17, and the site's move of its pin to it is an open pull request.
**Decision**: This change merges only when the site pins `opm-docs` 0.13.0 or later and its build is green.
**Rationale**: The merge publishes an `edge` bundle with `units` and placeholders at once.

## Decisions

The decisions of this change, with what was not chosen, are in `decisions.md`.

## The form in files

### Reconcile phases

None. Source, render, apply, prune and status do not change.

### The pin

`.opm-docs-version` MUST hold `v0.13.0`. The three refs of `.github/workflows/docs.yml` and the ref of
the job `publish-docs` in `.github/workflows/release.yml` MUST name `publish.yml@v0.13.0`. The new job
below MUST name the same ref. `task docs:pins:check` refuses a mismatch, as before.

### The docs config

`docs-kit.cue` MUST gain one line in the bundle `opm-controller`, with a comment that says what reads
it:

```cue
units: "opm-controller-module": key: "modules/opm_controller"
```

The file defaults to `.release-please-manifest.json`. With it, `task docs:bundle` writes
`"units": {"opm-controller-module": "0.2.2"}` into `out/opm-controller/manifest.json` on today's
tree.

### The release workflow

The job `module-manifest` MUST gain an output and one step, after the step that resolves the release
scripts:

```yaml
    outputs:
      controller_tag: ${{ steps.controller.outputs.tag }}
    steps:
      # ...
      - name: Name the controller release the module deploys
        id: controller
        continue-on-error: true
        run: |
          tag=$("${TOOLS}/hack/controller-module/controller-tag.sh")
          echo "tag=${tag}" >> "${GITHUB_OUTPUT}"
```

The step MUST assign what the script prints before it writes the output, so a script that fails stops
the step: a failure inside the argument of `echo` would not. The step MUST carry
`continue-on-error`, because the job that makes the module release public needs this job, and a
docs matter never holds a release. When the read fails, the manifest is still attached, the output
stays empty, and the new job below stops in `publish.yml` on the missing tag.

A new job MUST follow `module-publish-release`:

```yaml
  module-docs-refresh:
    name: Refresh the module version in the controller docs bundle
    needs: [module-manifest, module-publish-release]
    if: ${{ !cancelled() && needs.module-publish-release.result == 'success' }}
    permissions:
      contents: read
      packages: write
      id-token: write
    uses: open-platform-model/docs-kit/.github/workflows/publish.yml@v0.13.0
    with:
      project: opm-controller
      mode: revision
      tag: ${{ needs.module-manifest.outputs.controller_tag }}
      refresh-units: true
```

The explicit status check has the form of the module jobs before it: on the recovery dispatch the
skipped `release-please` job would otherwise skip the job. `publish.yml` reads the units from the
commit of `main` that the run is on. On a push that is the merge of the module's release pull
request, whose release manifest holds the new module version. The new job MUST NOT be a need of any job, so a failed refresh MUST NOT hold a release. The bundle then keeps the module version that it had, and a
re-run of the failed job recovers it. A second refresh with the same values stops with "units
already current".

`.github/workflows/docs.yml` MUST change only in its three refs and in three comment lines of its
header, which name the revision that a module release starts.

### The script

`hack/controller-module/controller-tag.sh [controller.cue]` MUST read the `Version` of the module's
controller package, `modules/opm_controller/controller/controller.cue` by default, with the same
line read as `manifest-image.sh`. It MUST print `v<Version>`. A value that is no release version MUST exit
1 with a message that names the file and the value. A missing file, or a call with more than one argument, MUST exit 2.

### The page

The planned page, whole, is `evidence/02-owner-page/install-the-controller.md`. The build MUST write
`docs/site/start/install-the-controller.md` with exactly that text: `cmp` of the two files MUST find
no difference. The planned page is the text that the owner chose, word for word, with the
fifteen replacements below. It MUST hold ten placeholders: four of the controller, four of the
controller module, two of the catalog.

#### Versions: the site placeholders take the place of the versions that the reader filled in

The owner's text has a section "Versions". It asks the reader to replace `<module version>`,
`v<controller version>` and `<catalog version>` by hand, and to read `<digest>` from the install
manifest. The site now fills the three versions, so the section goes. The digest is no version:
the reader still reads it from the file, and the sentence of step 1 on the image line says so.

| Place | The owner's text | The planned page |
| --- | --- | --- |
| The section "Versions", between "Before you begin" and "Steps" | Four bullets | Gone |
| Step 1, sample output, both lines | `<module version>` and `v<controller version>` | `{{opm:opm-controller-module.version}}` and `v{{opm:opm-controller.version}}` |
| Step 1, the kubectl path | "use the `<module version>` release from the releases" | "use the release `opm_controller-v{{opm:opm-controller-module.version}}` from the releases" |
| Step 1, the URL of `curl` | `opm_controller-v<module version>` | `opm_controller-v{{opm:opm-controller-module.version}}` |
| Step 1, the image line | "`<repository>:v<controller version>@sha256:<digest>`. Verify the signature, then apply:" | "`<repository>:v{{opm:opm-controller.version}}@sha256:<digest>`. Verify the signature with that digest, then apply:" |
| Step 3, the sentence before the sample Platform | "Otherwise apply `platform.yaml`, with `<catalog version>` as in Versions:" | "Otherwise apply `platform.yaml`:" |
| Step 3, the sample Platform | `version: "<catalog version>"` | `version: "{{opm:catalog-opm.version}}"` |
| Check that it worked, the sample | `v<controller version>` | `v{{opm:opm-controller.version}}` |

#### Facts: two corrections

| Place | The owner's text | The planned page | Why |
| --- | --- | --- | --- |
| Step 1, the warning on GitHub's Latest link | "Do not use `releases/latest/download/install.yaml`: it is retired." | "Do not use `releases/latest/download/install.yaml`: no module release is ever marked Latest." | "Retired" is true only while Latest names the old release `v0.7.5`. A stable controller release can take the Latest mark, and a controller release attaches no `install.yaml`. The new reason is true before and after: a module release is published with `make_latest=false`. |
| Step 6, the first paragraph | "The value `registryAuth.secretName` needs a module release that includes it (the latest does); add `--version <module version>` while your opm release pins an older one. Set it in `registry-auth-values.cue`:" | "Set the value `registryAuth.secretName` in `registry-auth-values.cue`:" | The value is in every module release from 0.1.2 on, and every opm release on core 1 pins a later one. |
| Step 6, the install command | `opm controller install --version <module version> -f registry-auth-values.cue` | `opm controller install -f registry-auth-values.cue` | The same. |
| Step 6, after a timed out install | "run `opm controller install --version <module version>` again. While your opm release pins a module without the value, every later install, `--rbac` included, takes `--version <module version>`." | "run `opm controller install` again." | The same. |

Every other sentence of the owner's text stands as it is. The text was compared with today's
page, with the history of the page and with the points of the source that
`evidence/02-owner-page/README.md` lists. It was not checked sentence by sentence against the code
of the cli.

#### What this change adds, and where each part stands

| Part | Place in the owner's text |
| --- | --- |
| The three sentences on a cluster from the core 2 line, with the link to the release notes | Step 1, a paragraph of its own after the paragraph "To upgrade, run it again ..." |
| The corrected sentences on an older build of the catalog | Step 3, a paragraph of its own after the two code blocks and before "`cluster` is the only valid name." |
| The line of "Before you begin" on a private registry | The text already holds it: "Private registry: a login (step 6)." Nothing is added. |
| The stable wording | The text already has it: the forms `X.Y.Z` and `vN`, and no sentence on a Pre-release mark. Nothing is added. |
| The step for a private registry | Step 6 of the text, less the three conditions of the table above |

The first plan also named the value `registryAuth.secretName` in the sentence on the other module
values. The owner's text has no such sentence: it links the README of the module, which lists
every value.

**The three sentences**, one paragraph in step 1, word for word:

```markdown
A cluster whose controller was built on core 2, which is every release before `v1.0.0-beta.11`, moves in this order: upgrade the controller, then set the Platform to a build of the opm catalog at `4.9.0` or later (step 3), then move each instance to a release of its module that is built on core 1. No pair of controller and catalog renders both generations, so a controller-managed instance reports `RenderFailed` from the controller upgrade until its own move; a failed render applies nothing and deletes nothing, and the workloads keep running. The [controller release notes](https://github.com/open-platform-model/opm-controller/releases) name the breaking changes of each release.
```

**The corrected sentences** of step 3, word for word:

```markdown
`{{opm:catalog-opm.version}}` is the newest build of the opm catalog. Any published build from `4.9.0` on works, and the [opm catalog](/catalogs/opm/4/) page lists them. The controller builds on core 1, and an older build of the catalog is on core 2. With an older build the Platform still reports `READY` `True` with reason `Generated`, and each instance that the controller renders stops with reason `RenderFailed`.
```

**The step for a private registry** is step 6 of the planned page, in the owner's words. Read it
in `evidence/02-owner-page/install-the-controller.md`. What each sentence of the step rests on:

- The value, the mount and the wait in `ContainerCreating`: the module and its render tests, and the e2e test of the feature.
- The refusal of a namespace that OPM does not manage, and the order "install, then create the Secret": the README of the module.
- The rollout error with no Platform: the cli returns it before it creates the Platform.
- The read after a refused pull, and the reason `ResolutionFailed`: the tests of the first section of `add-registry-auth` and its design.
- The token for GHCR: the owner's text. It was not checked against GitHub's docs in this plan.

#### What today's page says and the planned page does not

The owner's text is shorter than today's page. Each fact below stands on today's page and not on
the planned page. None of them is kept: a kept fact needs harm to a reader as its reason (a wrong
command, lost data, or a refused install that gives no hint), and none of them has it. The cli
and the controller report each case below with a message or a reason of their own.

| Place today | The fact that goes |
| --- | --- |
| The first two paragraphs | Examples of a controller-managed instance (kubectl, GitOps), and when to install the controller. That the module has a version train of its own. |
| Before you begin | What the module renders, which is why cluster-admin is needed. Why the host of the cli must reach both registries. What the mirror of an air-gapped cluster must hold. The three Flux kinds that a ModulePackage loads from. |
| Step 1, the install | That each opm release pins one module version, which the install uses by default. The order of the install's work: the resource definitions, the instance with its inventory, the rollout, the Platform last. The default of `--timeout`, five minutes. That the install first waits out objects of an earlier uninstall. That `--crds-only` applies the definitions that the binary carries, and refuses `--version`. |
| Step 1, the upgrade | That a second run with the same version and values changes nothing. |
| Step 1, the kubectl path | That the manifest is the module with its default values. Why the Latest link is wrong: two release trains. |
| Step 2 | The sample output of the rollout. |
| Step 3 | What a Platform is. That the controller's own instance does not depend on the Platform. What each field of the sample means, with `spec.skewPolicy`. The link to "Platforms and catalogs" stays. |
| Step 4 | The name of the controller's ClusterRole. What the built-in `edit` role covers. That a module with cluster-scoped objects needs a ClusterRole with a ClusterRoleBinding. That the value becomes the argument `--default-service-account`. The list of the other module values, and that the install refuses and names an unknown value. The link to the README of the module stays. |
| Step 5 | That a later values file is layered over the recorded values. The example `OPM_REGISTRY=mirror.example.com/cue opm controller install`. That the tag and the digest of the image are no values. |
| The two steps on access | That the controller applies the workloads. That each role can read the status of a ModuleInstance. That `--user` and `--group` need `--rbac`, and that only one of them can be given. That a RoleBinding to a role of a cluster-scoped kind grants nothing. |
| Check that it worked | What `Generated` and the column `CONTROLLER` mean. The two causes of a catalog version that does not resolve. The sample of the first log lines, with the line on the core version. |
| Related | The paragraph on `opm controller uninstall`: what it deletes and keeps, that it refuses while an instance holds the controller's finalizer, and what `--remove-finalizers` leaves behind. |

### The removals

| What goes | Where | What the removal changes |
| --- | --- | --- |
| The two release-please blocks | The install page, around the two samples of "Check that it worked" | The release pull request no longer rewrites the page. A released bundle names its own release through the placeholder that the site fills. |
| The page's entry in `extra-files` | `release-please-config.json`, the package `"."` | The release tool rewrites `internal/version/version.go` and no site page. |
| `TestInstallPageNamesThisRelease`, its two helpers and its constant | `internal/version/version_test.go` | `task dev:test` no longer fails on a page with no block. Three text tests take its place. |
| "The install page's controller version sits in release-please blocks" | The spec `release-automation` | Removed, with the placeholder requirement of `docs-bundle` in its place. |
| "The install page's version blocks are tested" | The spec `release-automation` | Removed, with the three new scenarios in its place. |
| The section "Versions on site pages", one pitfall line and one check line | `references/release-units.md` | They say the placeholder rule. |
| One pitfall line | `references/docs-bundles.md` | It says the placeholder rule. |
| "deps:cascade warns about install page drift and leaves the page unchanged" | The spec `deps-cascade` | Removed. No code changes: the task has had no such check since the sample versions left the page. |

The comment in `.tasks/cascade/cascade.sh` that says that release-please markers own the page's versions MUST stay. The org repo records a checksum of the script for this repo, so a change of the script MUST move the cascade pin in the same pull request. The comment is corrected with the next move of the pin (open-platform-model/opm-controller#384).

### The archive of add-registry-auth

1. Step 6 of the planned page closes its docs section. That section also asks for the value in the
   page's sentence on the other module values. The planned page has no such sentence: it links
   the README of the module, which lists `registryAuth.secretName`.
2. Every box of its `tasks.md` MUST be ticked: the sections on the module value, the render tests and
   the e2e test merged long ago, and their boxes were never ticked.
3. `openspec archive add-registry-auth` MUST bring its two deltas into the main specs.
4. The Purpose of the new spec `controller-registry-credentials` MUST be written by hand, in place of
   the sentence that the archive leaves:

   ```markdown
   The registry logins of the controller: one docker config file for every module, catalog and core pull, taken from a Secret that the administrator owns and the controller module mounts, never from a flag or a custom resource. It also says what a refused pull and a rotated login do, and what the docs say about a login that every instance shares.
   ```

## Rollout

Before the merge:

- The site MUST pin `opm-docs` 0.13.0 or later, and its build of every `main` MUST be green.
- The e2e check of this repo MUST be green on `main`.

Before the controller 1.0.0:

- This change MUST be on `main`.
- A run on a throwaway kind cluster MUST have walked the page; what it finds is a change of its own.

After version 1 of the controller module is released: the job `module-docs-refresh` MUST have run, and the
bundle of the controller 1.0.0 MUST record that version. The note that the public issue asks for
rides a release, not this change.

## Risks / Trade-offs

- [The site is not on 0.13.0 at the merge] → its builds stop on the first `edge` bundle with a placeholder. The merge waits for the site's pin.
- [The first real run of the refresh is the first module release after the merge] → a failure leaves the page with the module release from before, not a broken page. A re-run of the failed job recovers it.
- [The page of an `edge` build reads `vedge`] → accepted by the design of docs-kit: the build of every `main` is a check, not a published site.
- [The module version of a page can be newer than the one that a cli release pins] → the sample output says that it looks similar, and every module release that a bundle names deploys that controller.
- [Nothing refuses the current version written as a number on the page] → the reference text states the rule, and the three text tests hold the placeholders that exist. A fixed threshold such as `4.9.0` is a number by the same rule, because it never goes stale.
- [The step for a private registry was not walked on a cluster in this order] → the later cluster run walks it.
- [The owner's text is from October, and it was not checked sentence by sentence against the code of the cli] → it was compared with today's page, which states the same facts, and the later cluster run walks every command of it.
- [The planned page drops facts that today's page states] → the owner chose the shorter text. The design lists each dropped fact, so a later change can bring one back.
- [The kubectl path of the page changes: download, read the image line, verify, apply] → no test runs it; the image line of the released manifest was read, and the later cluster run walks the path.
- [The warning on GitHub's Latest rests on what Latest will name after the stable release] → the sentence is true in both cases: Latest never names a module release.

## Seam map

Settled at Architecture design.

| Part | Its tests go through | Catches | Misses | Outside systems |
| --- | --- | --- | --- | --- |
| The docs config and the site pages | Go tests in the package `test/docs`, which read `docs-kit.cue`, the release manifest, the release config, `.opm-docs-version` and the pages under `docs/site/` as text | A unit that is dropped or whose key is no package of the release config, a pin older than 0.12.0, a page that drops a placeholder, a release tool block on a site page, a retired sentence that comes back, a missing part of the private registry step | That the docs tool writes the unit into the bundle; how the filled page reads; whether the prose is right | None |
| The docs bundle check | `task docs:bundle:check`, which checks the pins and then builds and lints the bundle with the pinned docs tool; `task docs:bundle` for the built files | Pins that disagree, an unknown placeholder name, a `units` entry that the tool cannot read, a page that breaks the page dialect or a link, a bundle with no unit record | The fill at the site, and what the text says | The docs tool: the real binary of the pinned release, checked against its checksums |
| The release config | A Go test beside the test of the version constant, which reads `release-please-config.json` | A site page among the extra files of the controller package, and a missing version file | What the release tool does with the config | None |
| The release workflow file | A Go test beside the workflow tests of the manifest renderer, which reads `release.yml` as YAML | A missing refresh job, another mode or input, another permission, a job that does not wait for the public module release, a tag that does not come from the manifest job, a job that needs the refresh | That GitHub runs the file as written | None |
| The controller tag script | `hack/controller-module/controller-tag.sh`, run by a Go test on scratch files | A wrong tag, a value that is no release version and is still printed, a missing file that gives a tag | That the step of the job passes the output on | None |
| The main specs after the archive | `task openspec:check`, the strict validation of every main spec and every change | A delta that does not apply, a new spec that still holds the placeholder Purpose, a requirement over the length limit | Whether a requirement matches the code | None |
| What GitHub and the site run | Not proven by a test | Nothing | A real run of the refresh job, the signature of its revision, the fill of the placeholders at the site, and the build of every `main` with the word `edge`. No test of the repo can start a workflow or build the site. The trial built the revision of a published release locally. The first module release after the merge shows the job, and the site shows the fill. | GitHub Actions and the site: the real things, seen only in a run |
| The commands of the page on a cluster | Not proven by a test | Nothing | The sample outputs of the page, the kubectl path of step 1 and the private registry step end to end, and the instance reason for the one wrong pair that was not seen. The plan runs no cluster, and no test of the repo walks a docs page. A later run on a throwaway kind cluster walks the page. | A cluster: none in this change |

## Interface sheet

Settled at Program design.

### The docs config and the site pages

- Names: `docs-kit.cue`, the field `bundles."opm-controller".units."opm-controller-module".key`; `.release-please-manifest.json`; `.opm-docs-version`; the page `docs/site/start/install-the-controller.md`; the placeholders `{{opm:opm-controller.version}}`, `{{opm:opm-controller-module.version}}` and `{{opm:catalog-opm.version}}`.
- A caller must know: a placeholder gives the bare version, and the page writes the `v`. The site fills it; a local build shows it as written. The key of the unit is the package of the controller module in the release manifest.
- Hidden: how docs-kit reads the manifest and fills a page.

### The docs bundle check

- Names: `task docs:bundle:check` and `task docs:bundle`.
- A caller must know: the check prints `opm-docs check: opm-controller OK (10 pages)` and exits 0. The build writes `out/opm-controller/manifest.json`, whose `units` hold the module version. Both install the pinned `opm-docs` first.
- Hidden: the lint rules of docs-kit and what each refusal prints. The trial in `evidence/01-docs-tool-trial/README.md` shows the refusal of an unknown placeholder name.

### The release config

- Names: `release-please-config.json`, the list `packages.".".extra-files`.
- A caller must know: it holds `internal/version/version.go` and no path under `docs/site/`.
- Hidden: the other keys of the config.

### The release workflow file

- Names: the job `module-docs-refresh` of `.github/workflows/release.yml`; the output `controller_tag` of the job `module-manifest`; the inputs `project`, `mode`, `tag` and `refresh-units` of docs-kit's `publish.yml`.
- A caller must know: the job runs after `module-publish-release` succeeded, on a push and on the recovery dispatch. It revises the docs bundle of the controller release that `controller_tag` names. It holds `contents: read`, `packages: write` and `id-token: write`. No job needs it.
- Errors: the job stops in the called workflow when the tag is empty, which is the case after a failed read of the controller release.
- Hidden: how `publish.yml` builds, signs and promotes a revision, and its own refusals.

### The controller tag script

- Names: `hack/controller-module/controller-tag.sh [controller.cue]`.
- A caller must know: with no argument it reads `modules/opm_controller/controller/controller.cue` of the current directory. It prints one line, `v<Version>`, and exits 0.
- Errors: exit 1 when `Version` is not a release version, with the file and the value on standard error and nothing on standard output. Exit 2 when the file does not exist or the call has more than one argument.
- Hidden: how the line is read.

## Libraries

Settled at Program design.

- GitHub release of docs-kit, `opm-docs`, 0.7.1 to 0.13.0, known. Not a library of a package registry and not checked with a library sheet: it is the organisation's own tool, pinned by its release tag and checked against the checksums of the release. The trial in `evidence/01-docs-tool-trial/README.md` ran it.

## Docs

Settled at Slices and tests.

### New

- A reader of `references/docs-bundles.md` must learn that the bundle records the version of the controller module (`units` in `docs-kit.cue`), that a release of the module starts a docs revision that refreshes it for the controller release that the module deploys, and that a re-run of the failed job recovers a refresh.
- A reader of `references/docs-bundles.md` must learn the placeholders: the form, the six names, that the lint refuses another name, that the site fills them and that a local build shows them as written.

### Changed

- A site page names the current version of an OPM project through a placeholder, never as a number; a fixed version that stays true (a threshold such as `4.9.0`, or a release of the past) is a number. Search `references/release-units.md` for "Versions on site pages", "release-please markers" and "A page names no core, catalog or cli version", and `references/docs-bundles.md` for "outside the release-please markers".
- A revision is no longer always dispatched by hand: a module release starts one. Search `references/docs-bundles.md` for "dispatched by hand".
- The docs-kit pin is 0.13.0. Search the comments of `.github/workflows/docs.yml` and `.github/workflows/release.yml` for "revision" and add what the new job does.

### Retired

- `x-release-please-start-version` and `x-release-please-end` on a site page, and the words "release-please markers" for a site page.
- `TestInstallPageNamesThisRelease`.
- `opm_controller-v0.1.0`, `0.Y.Z`, `4.Y.Z` and `v1.0.0-beta.N` on the install page.

### Removed

none

## Slices

### S1: The docs bundle records the version of the controller module

Delivers: A build records the unit; The unit names a package of the release config; A dropped unit is refused; The pinned release records units
Seam: The docs config and the site pages; The docs bundle check
May affect: none
Depends on: none
Done when: `task dev:test` passes with the new tests, `task docs:bundle:check` passes, and `task docs:bundle` writes the module version of the release manifest into `units` of `out/opm-controller/manifest.json`.
Evidence: `evidence/01-docs-tool-trial/README.md` (outside tool: `opm-docs` 0.13.0 on the pin and the unit); `evidence/01-docs-tool-trial/pins-units-workflow.diff` (the pin and the unit)

### S2: A module release refreshes its version in the docs bundle

Delivers: A module release refreshes the bundle of the controller that it deploys; A controller release alone starts no refresh; The recovery dispatch refreshes too; The refresh holds no other grant; A failed refresh holds no release; The module names a release; The module names no release version; The file is missing; The manifest job names the controller release; A failed read holds no release
Seam: The release workflow file; The controller tag script
May affect: hack/controller-module/manifest/workflows_test.go
Depends on: S1
Done when: `task dev:test` passes with the new tests, and `task docs:pins:check`, `task cascade:wiring:check`, `task workflows:scan` and `task workflows:scan:test` pass.
Evidence: `evidence/01-docs-tool-trial/README.md` (outside tool: a local unit refresh of a published release with `opm-docs` 0.13.0, and the wiring check and the workflow scan on the planned workflow); `evidence/01-docs-tool-trial/pins-units-workflow.diff` (the job, the step and the script)

### S3: The install page takes the text that the owner chose, and add-registry-auth is archived

Delivers: The install page names its three versions through placeholders; No site page holds a release tool block; The release config names no site page; A catalog on another core major; A cluster from the core 2 line; A stable release; The install page (the scenario of the requirement "The shared login is documented as shared" of the change `add-registry-auth`, which the archive brings into the main specs)
Seam: The docs config and the site pages; The docs bundle check; The release config; The main specs after the archive
May affect: internal/version/version_test.go
Depends on: S1
Done when: `task dev:test` passes with the new tests, `cmp` finds no difference between `docs/site/start/install-the-controller.md` and `evidence/02-owner-page/install-the-controller.md`, `task docs:bundle:check`, `task cite-lint` and `task openspec:check` pass, and `openspec/changes/` holds no folder `add-registry-auth`.
Evidence: `evidence/02-owner-page/README.md` (the owner's text, the facts that the corrections rest on, and outside tool: `opm-docs` 0.12.0 and 0.13.0 on the planned page); `evidence/02-owner-page/install-the-controller.md` (the planned page); `evidence/01-docs-tool-trial/README.md` (the old test fails on a page with no block; the facts of the public issue and of the library source that the added sentences rest on; a dry archive of `add-registry-auth`, and the module release that first holds the value)
