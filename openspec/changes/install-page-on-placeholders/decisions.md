# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### Where do the three sentences on a cluster from the core 2 line stand, and what do they say?

> In step 1, after the paragraph on an upgrade: the order (the controller, the Platform, each instance), that no pair renders both generations while the workloads keep running, and the link

**Doubt:** The second sentence names RenderFailed only for an instance that the controller manages, because an instance that the cli owns shows another status; a reader with only cli-owned instances gets no sign to look for.

### Which controller release does the refresh revise?

> The release that the released module deploys, read from the module's own tree at its tag

**Doubt:** No run of the job was seen on GitHub: the choice rests on a read of how the site picks the controller bundle, and the first module release after the merge is the first real run.

### What does the plan prove with no cluster, and what waits for the run on a cluster?

> Proven now: the tool trial (the pin, the unit, the lint, a local unit refresh of a published release), the checks of the workflow file, and a dry archive. Left for the cluster run: the sample outputs, the private registry step end to end, the one wrong pair that was not seen, and the page as the site fills it

**Doubt:** The step for a private registry is written from the reviewed draft and the tests of the feature; nobody has walked it on a cluster in this order with the current cli, so a command of it can still be wrong.

### Which facts of the owner's text does this change correct?

> Two: the reason of the warning on GitHub's Latest link, and the three conditions of the step for a private registry that held only for an older module release

**Doubt:** The text was compared with today's page and with a few points of the source, not sentence by sentence with the code of the cli, so a short sentence of it can still be wrong where today's longer page is right.

### Which facts of today's page that the owner's text drops does the planned page keep?

> None: no dropped fact leaves a reader with a wrong command, with lost data or with a refused install that gives no hint

**Doubt:** The paragraph on the uninstall is the only place of the page that says what the option to remove finalizers leaves behind; a reader who looks for the uninstall on this page now finds only a link.

### Which release of the docs tool does the repo pin?

> 0.12.0, the first release that holds the placeholders, the units and the refresh

**Doubt:** 0.13.0 is published now and also carries a dependency fix that 0.12.0 lacks, so the newer release may be the better pin; the owner is asked.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| Do the controller docs get a page of their own for the move of a cluster from the core 2 line? | No page; the install page gets three sentences and a link to the release notes | owner |
| Does this change also bring the step for a private registry, and archive the change of the registry login? | Yes, the step now, in the same pull request, and the change folder of the feature is closed | owner |
| Where do the three sentences on a cluster from the core 2 line stand, and what do they say? | In step 1, after the paragraph on an upgrade: the order (the controller, the Platform, each instance), that no pair renders both generations while the workloads keep running, and the link | agent |
| What does the page say for a catalog on another core major than the controller? | What was seen: the Platform still reports Ready and Generated, and each instance that the controller renders stops with RenderFailed | agent |
| Which link is the link to the release notes? | The list of releases of the repository | agent |
| How does the page word the two places that are true only before a stable release? | The warning on GitHub's Latest keeps its rule and loses the sentence on Pre-release; the forms of the version option are the generic ones of the cli help, X.Y.Z and vN | agent |
| What stays out of this change? | The README of the repo, the diagnostics page, both changelogs, and the sample outputs that only a run on a cluster can replace | agent |
| Does the change remove the requirement of the cascade spec on install page drift? | Yes: remove it, with the reason that the page names its versions through placeholders and the task does not read the page | agent |
| How much of the reviewed draft of the page does this change take? | The whole draft: every step in its rewritten, shorter words, plus what this change adds | owner |
| Does this change close the public issue on the docs of the core 1 move, open-platform-model/opm-controller#382? | No: it corrects the page, which is the first half; the note in the next release stays open, so the pull request refers to the issue and does not close it | owner |
| What becomes of the section Versions of the owner's text? | It goes: the commands and the samples hold the three site placeholders, and the sentence of step 1 on the image line says where the digest is read | agent |
| Which facts of the owner's text does this change correct? | Two: the reason of the warning on GitHub's Latest link, and the three conditions of the step for a private registry that held only for an older module release | agent |
| Which facts of today's page that the owner's text drops does the planned page keep? | None: no dropped fact leaves a reader with a wrong command, with lost data or with a refused install that gives no hint | agent |
| Where do the parts that this change adds stand in the owner's text? | The three sentences stand in step 1 after the paragraph on an upgrade; the sentences on an older catalog build stand in step 3 after the two code blocks; the line of Before you begin on a private registry is the one that the text already holds; no sentence lists the other module values, because the text links the README of the module for them | agent |

### Do the controller docs get a page of their own for the move of a cluster from the core 2 line?

> No page; the install page gets three sentences and a link to the release notes

**Why:** No page; the install page gets three sentences and a link to the release notes. The documentation will not go live until some time after the v1 release.

**Not chosen:**

- Yes, a how-to page written from the rehearsed steps: A page to keep true, for docs that go live some time after the release
- No; it is part of the owner's own rewrite of the docs: The install page stays silent on the move

---

### Does this change also bring the step for a private registry, and archive the change of the registry login?

> Yes, the step now, in the same pull request, and the change folder of the feature is closed

**Why:** Yes, add the step now, in the same pull request, and close the feature's change folder.

**Not chosen:**

- No, the page changes only its versions; the step comes with the owner's rewrite: A released value stays out of the install page, and the change folder stays open

---

### Where do the three sentences on a cluster from the core 2 line stand, and what do they say?

> In step 1, after the paragraph on an upgrade: the order (the controller, the Platform, each instance), that no pair renders both generations while the workloads keep running, and the link

**Why:** The paragraph on an upgrade is where a reader with a running cluster reads. The design file holds the three sentences word for word.

**Not chosen:**

- A section of its own with a heading, after the steps: A heading makes it a part of the page of its own, which the owner turned down together with the page
- In step 3, beside the Platform: The reader meets the order only after the upgrade of step 1 is done

---

### What does the page say for a catalog on another core major than the controller?

> What was seen: the Platform still reports Ready and Generated, and each instance that the controller renders stops with RenderFailed

**Why:** The reasons are stable names of the API. The messages are the library's and already differ between two betas.

**Not chosen:**

- The same, with the two message texts quoted: The texts change with the library release, and one mix (the controller on core 1, an older catalog, a module on core 1) was read in the source and not seen on a cluster

---

### Which link is the link to the release notes?

> The list of releases of the repository

**Why:** The list holds every release with its notes, the corrected one included once it exists.

**Not chosen:**

- The page of the current release, through the placeholder of the controller version: In a build of main the placeholder is the word edge, so the link would lead nowhere there, and the notes of one release do not hold the breaking change of an earlier one
- The changelog file on the default branch: The page links the list of releases already, and a second target for the same notes is one more link to keep true

---

### How does the page word the two places that are true only before a stable release?

> The warning on GitHub's Latest keeps its rule and loses the sentence on Pre-release; the forms of the version option are the generic ones of the cli help, X.Y.Z and vN

**Why:** Both wordings are true today and after the stable release.

**Not chosen:**

- Remove the warning on Latest, and name the forms with the current module version and v1: Latest will name a controller release, which holds no install manifest, so the warning stays true; and v1 names a module major that is not released

---

### What stays out of this change?

> The README of the repo, the diagnostics page, both changelogs, and the sample outputs that only a run on a cluster can replace

**Why:** A released changelog entry is never rewritten, and the owner set a run on a throwaway cluster for later.

**Not chosen:**

- Also correct the README and the sample outputs now: The README names no OPM version, and a sample output written without a run is a guess

---

### Does the change remove the requirement of the cascade spec on install page drift?

> Yes: remove it, with the reason that the page names its versions through placeholders and the task does not read the page

**Why:** The change removes the last reason that the comment gives, so it is the place to bring the spec in line.

**Not chosen:**

- No: leave the requirement and correct only the comment: The spec would keep a requirement that no code meets, beside a comment that this change rewrites

---

### How much of the reviewed draft of the page does this change take?

> The whole draft: every step in its rewritten, shorter words, plus what this change adds

**Why:** it reads better

**Not chosen:**

- Only the step for a private registry, in the words of the draft, less the conditions that held only while a cli release pinned a module without the value: The page keeps its long form, and the reviewed text waits for a later change

---

### Does this change close the public issue on the docs of the core 1 move, open-platform-model/opm-controller#382?

> No: it corrects the page, which is the first half; the note in the next release stays open, so the pull request refers to the issue and does not close it

**Why:** recommendation: The second half needs a visible entry in a release, which this change must not make.

**Not chosen:**

- Yes: the corrected page and the three sentences are the note: The issue asks for a note in the next release, and no release note comes from a change whose type is hidden

---

### What becomes of the section Versions of the owner's text?

> It goes: the commands and the samples hold the three site placeholders, and the sentence of step 1 on the image line says where the digest is read

**Why:** The site fills every version that the section asked the reader to look up, and the digest is no version: the reader reads it from the file in step 1.

**Not chosen:**

- It stays, with only its line on the digest: A section of one line that repeats what step 1 says at the place where the reader needs it

---

### Which facts of the owner's text does this change correct?

> Two: the reason of the warning on GitHub's Latest link, and the three conditions of the step for a private registry that held only for an older module release

**Why:** Both are facts that changed or will change at the stable release. Where the text only says less than today's page, it stays as the owner chose it.

**Not chosen:**

- None: the text stands as it was reviewed: The text says that the Latest link is retired, which stops being true when a stable controller release takes the Latest mark; and no opm release on core 1 pins a module without the registry login value

---

### Which facts of today's page that the owner's text drops does the planned page keep?

> None: no dropped fact leaves a reader with a wrong command, with lost data or with a refused install that gives no hint

**Why:** A kept fact needs harm to a reader as its reason, and the design lists each dropped fact with none.

**Not chosen:**

- The paragraph on the uninstall and the list of the checks before an install: The cli refuses each of those cases with a message of its own, and the owner chose the shorter text

---

### Where do the parts that this change adds stand in the owner's text?

> The three sentences stand in step 1 after the paragraph on an upgrade; the sentences on an older catalog build stand in step 3 after the two code blocks; the line of Before you begin on a private registry is the one that the text already holds; no sentence lists the other module values, because the text links the README of the module for them

**Why:** Each part stands where the first plan put it, and the owner's text has the same step order.

---

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| The docs bundle records the version of the controller module | public-contract | The site fills the module version of the install page from this record, and its build stops on the page when no bundle holds it. | agent |
| A release of the controller module refreshes its version in the docs bundle | security | The job may push and sign a docs bundle, so a wrong grant or a wrong start gives a publish right to a run that must not have it. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| How does a release of the controller module reach the docs bundle? | A job of the release run, after the module release is public, calls the shared publish workflow for a docs revision that refreshes the units | agent |
| Which controller release does the refresh revise? | The release that the released module deploys, read from the module's own tree at its tag | agent |
| How is a refresh that failed recovered? | By a re-run of the failed job of the release run; the docs workflow gets no new input | agent |
| What takes the place of the test that held the page to the release version? | Text tests: the page names its three versions through placeholders, no site page holds a release tool block, and the release config rewrites no site page | agent |
| Test seam of the docs config and the site pages: where do its tests go? | Go tests in a package under test/ that read docs-kit.cue, the release manifest, the release config and the pages under docs/site as text | agent |
| Test seam of the docs bundle check: where do its tests go? | task docs:bundle:check, which checks the pins and then builds and lints the bundle with the pinned docs tool | agent |
| Test seam of the release config: where do its tests go? | a Go test beside the test of the version constant, which reads release-please-config.json | agent |
| Test seam of the release workflow file: where do its tests go? | a Go test beside the workflow tests of the manifest renderer, which reads release.yml as YAML | agent |
| Test seam of the script that names the deployed controller release: where do its tests go? | hack/controller-module/controller-tag.sh, run by a Go test on scratch files | agent |
| Test seam of the main specs after the archive: where do its tests go? | task openspec:check, the strict validation of every main spec and every change | agent |
| Test seam of what GitHub and the site run: is it proven by a test? | Not proven by a test | agent |
| Test seam of the commands of the page on a cluster: is it proven by a test? | Not proven by a test | agent |
| Which release of the docs tool does the repo pin? | 0.12.0, the first release that holds the placeholders, the units and the refresh | agent |

### How does a release of the controller module reach the docs bundle?

> A job of the release run, after the module release is public, calls the shared publish workflow for a docs revision that refreshes the units

**Why:** The release run already calls the shared workflow for the bundle of a controller release. The trial built such a revision from a published release.

**Not chosen:**

- The release run starts the docs workflow by dispatch, and that workflow gets a new input: One more workflow run to find when it fails, and a new input on the docs workflow for a call that the release run can make itself
- By hand, after each module release: A missed hand step leaves the page with an older module release

---

### Which controller release does the refresh revise?

> The release that the released module deploys, read from the module's own tree at its tag

**Why:** Only the module knows which controller it deploys, and it says so in a package of its own.

**Not chosen:**

- The newest controller release that the release manifest on main names: While a controller release is out and the module that deploys it is not, a module release would write its version into the bundle of a controller that it does not deploy

---

### How is a refresh that failed recovered?

> By a re-run of the failed job of the release run; the docs workflow gets no new input

**Why:** A re-run of one failed job keeps the outputs of the jobs before it, and the repo recovers its release runs that way already.

**Not chosen:**

- A new input of the docs workflow, for a refresh by hand: One more input and a changed requirement of the docs workflow, for a case that a re-run of the job covers

---

### What takes the place of the test that held the page to the release version?

> Text tests: the page names its three versions through placeholders, no site page holds a release tool block, and the release config rewrites no site page

**Why:** The three tests fail on today's tree and pass on the planned one, and each guards one line of the design.

**Not chosen:**

- Nothing: the docs tool and the site are enough: Nothing in this repo would notice a page that drops a placeholder for a number, and the build needs a failing test for each slice
- A test that refuses any version literal on the page: The page must name some versions as facts, such as the first catalog build on core 1, so the test would need a list of exceptions

---

### Test seam of the docs config and the site pages: where do its tests go?

> Go tests in a package under test/ that read docs-kit.cue, the release manifest, the release config and the pages under docs/site as text

**Why:** Catches: a unit that is dropped or whose key is no package of the release config, a page that drops a placeholder, a release tool block on a site page, a retired sentence that comes back, a part of the private registry step that is missing. Misses: that the docs tool writes the unit into the bundle, how the filled page reads, whether the prose is right. Outside systems: none.

---

### Test seam of the docs bundle check: where do its tests go?

> task docs:bundle:check, which checks the pins and then builds and lints the bundle with the pinned docs tool

**Why:** Catches: pins that disagree, an unknown placeholder name, a units entry that the tool cannot read, a page that breaks the page dialect or a link. Misses: the fill at the site, and what the text says. Outside systems: the docs tool, the real binary of the pinned release, checked against its checksums.

---

### Test seam of the release config: where do its tests go?

> a Go test beside the test of the version constant, which reads release-please-config.json

**Why:** Catches: a site page among the extra files of the controller package, and a missing version file. Misses: what the release tool does with the config. Outside systems: none.

---

### Test seam of the release workflow file: where do its tests go?

> a Go test beside the workflow tests of the manifest renderer, which reads release.yml as YAML

**Why:** Catches: a missing refresh job, another mode or input, another permission, a job that does not wait for the public module release, a tag that does not come from the manifest job. Misses: that GitHub runs the file as written. Outside systems: none.

---

### Test seam of the script that names the deployed controller release: where do its tests go?

> hack/controller-module/controller-tag.sh, run by a Go test on scratch files

**Why:** Catches: a wrong tag, a version that is no release version and is still printed, a missing file that gives a tag. Misses: that the step of the job passes the output on. Outside systems: none.

---

### Test seam of the main specs after the archive: where do its tests go?

> task openspec:check, the strict validation of every main spec and every change

**Why:** Catches: a delta that does not apply, a new spec that still holds the placeholder Purpose, a requirement over the length limit. Misses: whether a requirement matches the code. Outside systems: none.

---

### Test seam of what GitHub and the site run: is it proven by a test?

> Not proven by a test

**Why:** No test of the repo can start a workflow or build the site. Misses: a real run of the refresh job, the signature of its revision, the fill of the placeholders at the site, and the build of main with the word edge. The trial built the revision of a published release locally; the first module release after the merge shows the job, and the site shows the fill.

---

### Test seam of the commands of the page on a cluster: is it proven by a test?

> Not proven by a test

**Why:** The plan runs no cluster, and no test of the repo walks a docs page. Misses: the sample outputs of the page, the private registry step end to end, and the instance reason for the one wrong pair that was not seen. The owner set a run on a throwaway kind cluster for later; it walks the page.

---

### Which release of the docs tool does the repo pin?

> 0.12.0, the first release that holds the placeholders, the units and the refresh

**Why:** The trial of the plan ran the lint, the units and a unit refresh with 0.12.0, and only the lint and the build were run again with 0.13.0.

**Not chosen:**

- 0.13.0, the newest published release: It was published on 2026-12-17, after the trial of this plan ran every part with 0.12.0; its feature changes only the pull that the site runs

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| Where does the release run read the controller release that the module deploys? | In a step of the job that attaches the install manifest, as an output of that job | agent |
| Is the read a script or text in the workflow, and what does it answer on a bad input? | A script, hack/controller-module/controller-tag.sh: it prints v<version>, exits 1 on a version that is no release version, and exits 2 on a missing file or a wrong call | agent |
| Where do the new tests live? | The page and docs config tests in a new package test/docs, the release config test beside the test of the version constant, the workflow and script tests beside the workflow tests of the manifest renderer | agent |
| Does the move of the docs tool need a library sheet? | No: it is the organisation's own tool, pinned by its release tag and checked against its checksums, and the trial ran it | agent |
| What happens to the module release when the read of the controller release fails? | The step may fail: the job still attaches the manifest, the output stays empty, and the refresh job then stops on the missing tag | agent |

### Where does the release run read the controller release that the module deploys?

> In a step of the job that attaches the install manifest, as an output of that job

**Why:** The tree is there, and the output of a job that passed stays when a later job is run again.

**Not chosen:**

- In the job that resolves the module release, through the GitHub API: A second way to read a file of the tag, beside a job that holds the tree
- In a job of its own: A runner and a checkout more, for one line

---

### Is the read a script or text in the workflow, and what does it answer on a bad input?

> A script, hack/controller-module/controller-tag.sh: it prints v<version>, exits 1 on a version that is no release version, and exits 2 on a missing file or a wrong call

**Why:** A script has a test, and it follows the release scripts beside it.

**Not chosen:**

- Lines in the step of the workflow: No test of the repo runs the text of a step, and a recovery run could not take a corrected version from main

---

### Where do the new tests live?

> The page and docs config tests in a new package test/docs, the release config test beside the test of the version constant, the workflow and script tests beside the workflow tests of the manifest renderer

**Why:** Each test stands beside what it reads, and task dev:test runs every one of the three places.

**Not chosen:**

- All of them in the version package, where the old page test stood: The version package would hold tests of pages and of the docs config that read nothing of the version

---

### Does the move of the docs tool need a library sheet?

> No: it is the organisation's own tool, pinned by its release tag and checked against its checksums, and the trial ran it

**Why:** The change adds no library of a package registry. The Libraries section names the tool and its two versions.

---

### What happens to the module release when the read of the controller release fails?

> The step may fail: the job still attaches the manifest, the output stays empty, and the refresh job then stops on the missing tag

**Why:** The refresh is the only reader of the output, and the shared workflow refuses an empty tag with a clear message.

**Not chosen:**

- The step fails the job, and the release of the module stays a draft: A docs matter would hold a release, against the rule that a docs failure never holds one

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| Which title and which commit types does the change take? | One pull request with the title of a docs change of the site; the section commits take docs, ci and test | agent |
| What does the plan prove with no cluster, and what waits for the run on a cluster? | Proven now: the tool trial (the pin, the unit, the lint, a local unit refresh of a published release), the checks of the workflow file, and a dry archive. Left for the cluster run: the sample outputs, the private registry step end to end, the one wrong pair that was not seen, and the page as the site fills it | agent |
| How is the change cut into slices? | Three slices in one pull request: the pin and the unit; the refresh at a module release; the page in the owner's text with the archive of the registry login change | agent |

### Which title and which commit types does the change take?

> One pull request with the title of a docs change of the site; the section commits take docs, ci and test

**Why:** The type follows what ships, and nothing ships: the image and the module are untouched.

**Not chosen:**

- A title of the type ci: The page is what a reader gets, and the pin and the workflow serve it; both types are hidden, so the choice changes no release

---

### What does the plan prove with no cluster, and what waits for the run on a cluster?

> Proven now: the tool trial (the pin, the unit, the lint, a local unit refresh of a published release), the checks of the workflow file, and a dry archive. Left for the cluster run: the sample outputs, the private registry step end to end, the one wrong pair that was not seen, and the page as the site fills it

**Why:** Every part that the build writes has a check that runs with no cluster.

**Not chosen:**

- Hold the plan until the cluster run is done: The owner set the cluster run for later, and no decision of the plan depends on its outputs

---

### How is the change cut into slices?

> Three slices in one pull request: the pin and the unit; the refresh at a module release; the page in the owner's text with the archive of the registry login change

**Why:** The page is written whole from one text, and the archive needs the step that this page gains.

**Not chosen:**

- Four slices, with the words of the page in three of them, as the first plan had it: The page is now written whole from one text, so a later slice of page words would have tests that pass before its code
- Two pull requests: the pin, the unit and the refresh first, the page after it: No consumer needs a published pin between the two parts, so the rule of the repo gives one pull request
