# Build report: install-page-on-placeholders

Base: main

The local branch `main` of this checkout is one commit behind `origin/main`, and the working branch starts at `origin/main` (`4d6a063a`). Every comparison of this build used `origin/main`.

## Slices

- S1, the docs bundle records the version of the controller module:
  - `90624f4b` test(docs): cover the unit record and the docs tool pin
  - `863d90a9` test(docs): cover the unit record and the pin within the line limit (a test correction, see Disputed tests)
  - `bbeac7cb` ci(deps): pin docs-kit 0.13.0 and record the controller module unit
- S2, a module release refreshes its version in the docs bundle:
  - `51c00df4` test(controller-module): cover the docs refresh job and the tag script
  - `a1863b90` ci(release): refresh the docs bundle unit after a module release
- S3, the install page takes the text that the owner chose, and add-registry-auth is archived:
  - `9e8a5a50` test(docs): cover the install page text and the release config
  - `505dd9a0` docs(site): take the chosen install page text and archive registry auth

## What the checks printed

- S1: `task docs:pins:check` printed `OK: every docs-kit publish.yml ref names v0.13.0.` `task docs:bundle` printed `opm-docs build: out/opm-controller (10 pages)`, and `out/opm-controller/manifest.json` holds `"units": {"opm-controller-module": "0.2.2"}`, the value of `modules/opm_controller` in `.release-please-manifest.json`. `task docs:bundle:check` printed `opm-docs check: opm-controller OK (10 pages)`.
- S2: `shellcheck hack/controller-module/controller-tag.sh` reported nothing, and the script prints `v1.0.0-beta.13` on this tree. `task cascade:wiring:check` printed `cascade wiring: ok` (offline, the copy of the `.github` files was not compared). `task workflows:scan` printed `No findings to report.` with zizmor 1.33.1. `task workflows:scan:test` printed `workflows-scan test: 37 passed`.
- S3: `cmp` of `docs/site/start/install-the-controller.md` and `evidence/02-owner-page/install-the-controller.md` printed nothing and exited 0, after the copy, after `task dev:fmt` and after the code commit. The page holds ten placeholders: four `{{opm:opm-controller.version}}`, four `{{opm:opm-controller-module.version}}` and two `{{opm:catalog-opm.version}}`. It holds no `x-release-please`, no `<module version>`, no `<controller version>` and no `<catalog version>`. `openspec archive add-registry-auth -y` printed `+ 6 added` for `controller-module`, `+ 4 added` for the new spec `controller-registry-credentials` and `Totals: + 10, ~ 0, - 0`, and archived the change as `2026-12-17-add-registry-auth`. `task cite-lint` printed `312 files checked, 1461 skipped, 0 findings`. `task openspec:check` printed `Totals: 62 passed, 0 failed (62 items)`.
- At each code commit and at the docs commit: `task dev:test` passed (21 packages ok, none failed), and `task check:commit` passed (`0 issues.` from the linter, `Totals: 62 passed, 0 failed (62 items)` from the OpenSpec check).

## Assumptions

Test writer, S1:

- Does the test check the key against the literal `modules/opm_controller`? Yes. The requirement names that key.
- What if the unit names a `file`? No `file` field, or exactly `.release-please-manifest.json`, passes. Any other file fails.
- What is "a version without v"? A value with no leading `v` that is a valid SemVer version.
- What is "v0.12.0 or a later one"? One valid SemVer tag that is not older than `v0.12.0`. A prerelease of 0.12.0 counts as older.
- Does the test assert the value `0.2.2`? No. The value changes with each module release, so only the tool run of "A build records the unit" reads it.
- "A dropped unit is refused" is covered by the test of the real file, which fails and names the unit when the unit is gone. No test removes the unit from a copy.

Test writer, S2:

- How do the tests show that the output of the job is what the script prints? They run the text of the step in bash on a scratch tree, with `TOOLS` set to the repo root, and read the output file. A step that holds a workflow expression in its script text fails.
- What counts as "may fail without failing its job"? A step that exits non-zero must carry `continue-on-error: true`. In both cases the output must be empty after a failed read.
- How strict is the check of the docs-kit ref? The job must call `publish.yml` at the release that `.opm-docs-version` names, so a later move of the pin does not break the test.
- How strict is "runs only on its success"? The condition must hold `needs.module-publish-release.result == 'success'`, joined with `&&`, and no `||`.
- How strict is the recovery case? The condition must start with `!cancelled()` and must not name `release-please` or `github.event_name`.
- Must the refresh job need `module-manifest`? Yes. A job reads the outputs only of a job that it needs.
- How is `refresh-units` read? As the YAML boolean `true`.
- What must the script print? `v1.0.0-beta.13` and a newline, and nothing more.
- What must standard error name in the exit 1 case? The default path of the controller package and the value `next`.

Code writer, S2:

- What counts as a release version? SemVer 2.0.0 with an optional prerelease and no build metadata.
- What does the script do on more than one argument? It prints its usage and exits 2, as `manifest-image.sh` does.
- What does the script do when the file has no `Version` line? The value is empty, so it exits 1.

Test writer, S3:

- How are "the step that creates the Platform" and "the step that installs the controller" found? By the start of the step title. The step for a private registry is found by its content: the step that holds `registryAuth.secretName`.
- What counts as "an older build gives `BuildFailed`"? A sentence of the Platform step that holds `BuildFailed` and the word "older". `BuildFailed` under "Check that it worked" is allowed.
- What counts as "names `Generated` and `RenderFailed` for an older build"? One paragraph of the Platform step that holds both code spans and the word "older".
- How is the order of the move tested? One paragraph of the install step holds "core 2", then "controller", then "Platform", then "instance", with "applies nothing", "deletes nothing" and the link to the releases.
- What is "a sentence on a Pre-release mark"? Any line with "pre-release" or "prerelease", in any case. The code span `v0` is refused too. The forms are one paragraph that holds `--version`, `X.Y.Z` and `vN`.
- What is "the pages under `docs/site/`"? Every regular file under that folder.
- How is "how to create the Secret" tested without a fixed Secret name? The test reads the name from the values sample and requires a `create secret` line in `opm-system` with that name, and for the rotation a kubectl line with that name before the restart of the Deployment.

Code writer, S3:

- The archive folder takes the date of the machine, `2026-12-17`.

Docs writer:

- Do the reference files name the job `module-docs-refresh`? Yes. It is a job name, and the file already names the job `publish-docs`.
- Does the pointer to the issue on revisions by hand stay in `references/docs-bundles.md`? No. Its premise, that every revision is dispatched by hand, is no longer true.
- Which file holds the placeholder rule? `references/docs-bundles.md` holds the form and the names. `references/release-units.md` holds the rule of the release side and points there.

## Bugs, fix slices and leads

- Bugs fixed: none. Bugs left: none. Fix slices: none.
- Lead: the requirement on the move from the core 2 line also asks for the catalog build `4.9.0` and for the sentence that the workloads keep running. Its scenario names neither, so no test asserts them. The page holds both.
- Lead: the requirement on the shared login says that the token should be read-only and limited to the packages that users may use. Its scenario does not name this, so no test asserts it.
- Lead: "not a release version" is defined only by the example `next`. No test covers a value with a leading `v`, an empty value or a file with no `Version` line.
- Lead: "module-docs-refresh stops on the missing tag" rests on docs-kit's `publish.yml`, which is outside the repo. The tests show only that the tag comes from the output `controller_tag` and that the output is empty after a failed read.
- Lead: `openspec/specs/release-automation/spec.md` and `openspec/specs/deps-cascade/spec.md` still hold the three requirements that this change removes. They go at the archive of this change.
- Lead: `references/release-units.md` now points to `references/docs-bundles.md` for the form and the names of the placeholders.
- Lead, process: the first code writer of S1 edited the pin file and the workflow refs with `sed -i`, against the brief. The diff was read line by line, and a second code writer checked it against the tasks.
- No flaky spec of the envtest suites appeared in any run of `task dev:test`.

## Disputed tests

- S1: the first code writer reported three lines of the committed tests as wrong in form: `test/docs/pin_test.go:24`, `test/docs/units_test.go:77` and `test/docs/units_test.go:79` are longer than 120 characters, and `task dev:lint` failed on them (`3 issues: * lll: 3`). The slice's tests passed with its code. Ruling, by the repo's written lint rule and not by the owner: `.golangci.yml` turns on `lll` and exempts only `api/*` and `internal/*`, so the rule backs the code writer. The spec says nothing on line layout. A fresh test writer wrapped the three lines and changed no assertion, no expected value and no message text. The corrected tests were red again for the right reason while the code was set aside. Correction commit: `863d90a9`. A fresh code writer then checked the code that was set aside, changed nothing and ran the gates.

## Guard tests

None.

## Base failures and checkout failures

None. Every command ran with `env -u GOTOOLCHAIN` in front, as the machine note of this run asks. The variable was not set in the shell of this session, so the form changed nothing.

## Failed checks

- S1, round 1 of the code writer: `task dev:lint` failed on the three long lines of the committed tests (above). The code was set aside with `git stash`, the tests were corrected and committed, the code was brought back, and the second code writer's run of `task dev:fmt dev:vet dev:lint dev:test` passed.
- The red check, the test lock, the test command and the check command failed at no other step.
- `task dev:e2e` did not run: this machine runs no cluster. The checks of the pull request on GitHub run it.

## Stops

None.

## Owner's standing answers

The owner's standing answers for the builds of the V1 road hold for this build: branch commits with a scope that the repo guide does not list or with no scope, one extra fix round for text-only findings, text findings that are left after it, branch commits that mix pin classes, the three kinds of branch commit title, and the flaky envtest specs. The build needed none of them.

## Docs

- Docs commit: `3caba675` docs(references): state the placeholder rule and the unit refresh. It changes `references/docs-bundles.md`, `references/release-units.md` and three comment lines in the header of `.github/workflows/docs.yml`.

## Commands

- Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules
- Check command: `task check:commit`, passed at each code commit and at the docs commit (`0 issues.`, `Totals: 62 passed, 0 failed (62 items)`)

## Fix round

Base: main

The first verify pass reported three findings and one suggestion. The owner answered two questions in the Inbox on 2026-12-17, and one fix round followed.

### Findings

- The comment edit in `.tasks/cascade/cascade.sh` broke the rule of `references/release-cascade.md` that a change of a cascade file moves the cascade pin in the same pull request: the org repo records a checksum of the script, and `cascade-task.yml` compares it on a pull request that touches `.tasks/cascade/`. Route: Owner, then Fix. The owner's answer: "Drop the comment edit from this change; I open an issue so the comment is corrected with the next pin move". Outcome: the two comment lines are back to the text of `origin/main` (`git diff --quiet origin/main -- .tasks/cascade/cascade.sh` exits 0), and task 3.5, the removals table of the design and the proposal say that the file does not change and why. The comment still says that release-please markers own the versions of the install page. It is corrected with the next move of the pin: open-platform-model/opm-controller#384.
- The `test/` row of the Layout block in `AGENTS.md` did not name the new folder `test/docs/`. Route: Fix. Outcome: the row names `docs`.
- The plan commit `72f9c7f6` has a body, against the repo's rule of no body. Route: Past commit. The owner's answer: "Keep it, here and for the same finding in the later V1 changes". Outcome: kept, with the record below.
- Suggestion: the proposal said that three test files are new, and the diff adds five. Fixed with the findings: the proposal says five.

### Questions put to the owner

- The plan changes a two-line comment in the cascade script, which would turn a check of the pull request red: drop the edit, or keep it with a change in the org repo and a move of the seven pins? Answer: drop it.
- One plan commit on the branch has a three-sentence body: keep it? Answer: keep it, here and for the same finding in the later V1 changes.

The answer on the comment changed no entry of the ledger: no entry settled the comment edit, and the requirement of the cascade spec on install page drift is still removed.

### Commits

- `60f37942` docs: keep the cascade script as on main and name the docs tests

One code writer made every fix, and the round had no test writer: no finding needed a test changed or added. The test lock against `4886a0bb` printed nothing. `task dev:test` passed (21 packages ok, none failed). `cmp` of the install page and the planned page found no difference.

### Leads

- The comment near the end of `.tasks/cascade/cascade.sh` is false until the next move of the cascade pin (open-platform-model/opm-controller#384).
- The leads of the first verify pass stand: the scope `site` on a commit that also changes the release config and the main specs, the stub of the tag script in a tests commit, three small repeats in the new test code, the tier table of `references/testing-and-lint.md` that does not name `test/docs/`, the condition on `opm-docs serve` in `references/docs-bundles.md` that the pin now always meets, and the wording of the shared login in step 6 of the page, which is the owner's text.

### Commands

- Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules
- Check command: `task check:commit`, passed at the fix commit (`0 issues.`, `Totals: 62 passed, 0 failed (62 items)`)

### Answers

- Answer: past | 72f9c7f6fbf8352feda26ef2f0ba8a454373a651 | keep | commit has a body, owner's answer of 2026-12-17 on a past commit with a body | 2026-12-17T17:20Z

## Fix round

Base: main

The second verify pass, after the fix round above, reported three findings, and each is about text only. The owner's standing answer on a second fix round for text-only findings ("Yes, in all seven changes", extended on 2026-12-13 to every V1 change) allows one more round without a question, once. This is that round. One fresh writer changed text only, and one more verify pass follows.

### Findings

- The reference text of this change said that a site page names a version through a placeholder, "never as a number". The install page and its spec write fixed thresholds as numbers (`4.9.0`, `v1.0.0-beta.11`). Route: Fix, in the reference text and never on the page. Outcome: `references/docs-bundles.md` and `references/release-units.md` limit the rule to the current version of a project, and say that a fixed version that stays true (a threshold, or a release of the past) is written as a number. The risk line and the docs line of the design say the same.
- The first slice block of the design had five fields and no `May affect:` line, against the design rule of `openspec/config.yaml` (six fields). Route: Fix. Outcome: the block holds `May affect: none`.
- The design held no RFC 2119 keyword, against the design rule of `openspec/config.yaml` and the constitution. Route: Fix. Outcome: the sentences of the design that were already normative carry a keyword (the pin, the docs config, the release workflow, the script, the page, the removals, the archive and the rollout). No requirement was added or removed, and no value, name or code block changed. The owner sees the rewordings in the result review: 111 archived designs of this repo hold no such keyword either, so a narrower rule may suit the repo better than an edit of each design.

Suggestions of the same pass, fixed in the same commit:

- The design said that `docs.yml` changes only in its three refs. It now also names the three comment lines of its header.
- The proposal's list of files did not name `AGENTS.md`. It does now.
- The design did not say that the tag script exits 2 on a call with more than one argument. The section on the script and the interface sheet say it now. The script, the spec and the tests did not change.

Not fixed: the requirement on the move from the core 2 line also asks for the catalog build `4.9.0` and for the sentence that the workloads keep running, and no test asserts them. A fix needs a test, so it is no text finding. The page holds both. It stays a lead.

### Findings about past commits that the owner's standing answers cover

- `60f37942` docs: keep the cascade script as on main and name the docs tests: the commit has no scope. The standing answer on a branch commit with no scope keeps it.
- `505dd9a0` docs(site): take the chosen install page text and archive registry auth: the scope `site` is not one that the repo guide lists. The standing answer on commit scopes on the branch keeps it.

The commit of this round and the commits of the two reports carry scopes that the repo guide does not list either (`references`, `openspec`). A commit that records such answers cannot record itself.

### Commits

- `83af0aac` docs(references): limit the placeholder rule to the current version

The round had no test writer. The test lock against `a2c22876` printed nothing. `task dev:test` passed (21 packages ok, none failed). `cmp` of the install page and the planned page found no difference, and `.tasks/cascade/cascade.sh` equals the file of `origin/main`.

### Commands

- Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules
- Check command: `task check:commit`, passed at the fix commit (`0 issues.`, `Totals: 62 passed, 0 failed (62 items)`)

### Answers

- Answer: past | 60f37942d60cd7c8a67e0f33048a0d0f43c0aed9 | keep | commit has no scope, owner's standing answer of 2026-12-12 on a branch commit with no scope | 2026-12-17T17:35Z
- Answer: past | 505dd9a03218b9e90ec6287b7417e68eca4d0dfe | keep | scope site is not listed in the repo guide, owner's standing answer of 2026-12-12 on commit scopes on the branch | 2026-12-17T17:35Z
