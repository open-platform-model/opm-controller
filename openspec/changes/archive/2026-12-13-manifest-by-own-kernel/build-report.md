# Build report: manifest-by-own-kernel

Base: main

Working branch: `manifest-by-own-kernel`. Every range of this build was read against `origin/main` (`f7d32cef`), because the local `main` of the clone is seven commits behind it. Nothing of the build is pushed: the remote branch holds only the two plan commits (`934db516`, `e026782a`), and the push check allows no other commit before the result gate has its outcome. The draft pull request is open-platform-model/opm-controller#359.

The build started at the first slice, with the plan gate already recorded. It is no resume, and it had no stop.

## Slices and commits

- S1: The renderer
  - `3698b5b8` test(controller-module): cover the install manifest renderer (tests commit, `Tests-For: S1`)
  - `e3b37e39` ci(controller-module): add the install manifest renderer
- S2: The workflows call the renderer
  - `75e1c36b` test(controller-module): cover the render steps of the workflows (tests commit, `Tests-For: S2`)
  - `8f50a745` ci(controller-module): call the manifest renderer from the workflows

No commit carries a type that releases in this repo. The scope `controller-module` is the one of the pull request title.

## The byte compare with the pinned cli

The bar of the change is that the manifest keeps its bytes. The build session ran the compare once itself, after the code writer of S2 had run it, with an unchanged copy of `evidence/01-kernel-render-compare/compare.sh.txt`, the renderer of the branch and the released cli `v1.0.0-beta.14`, the tag that `.opm-cli-version` names (`opm version 1.0.0-beta.14 (d48ebc63)`). The cli ran with a fresh home folder, without `OPM_CONFIG` and with `KUBECONFIG=/nonexistent`.

```text
RENDER_DIR='go run ./hack/controller-module/manifest/cmd' \
RENDER_REG='go run ./hack/controller-module/manifest/cmd --version 0.1.2' \
compare.sh <worktree> <opm binary> <out folder>
```

The script exited 0 and its last line was `equal bytes`. Each pair was also compared by hand with `cmp`.

| Compare | sha256 of both files | Size |
| --- | --- | --- |
| The module directory: cli against the renderer | `7bc95d6d4657d5beb2957c8f45d5e1636b1c4cce606b88be2514c46c8363a12d` | 116154 bytes, 2127 lines, 22 objects |
| The published module 0.1.2 from the registry: cli against the renderer | `fe111d899272d899b7f265b0a3f4df53a3230bfa8ab812f10968aebaf9aa798a` | 115786 bytes, 2124 lines, 22 objects |
| The asset `install.yaml` of the release `opm_controller-v0.1.2` against the renderer's render of 0.1.2 | `fe111d899272d899b7f265b0a3f4df53a3230bfa8ab812f10968aebaf9aa798a` | 115786 bytes |

Both hashes are the two that `evidence/01-kernel-render-compare/sha256.txt` holds from the run on `main`. All 22 objects of the renderer's manifest carry `app.kubernetes.io/managed-by: opm-cli`.

## The gates that the tasks name

Each ran alone, and each line below is the output of the build session's own run on the tree of the last code commit.

- `go test ./hack/controller-module/...` (uncached): `ok` for the package `manifest` and for the package `manifest/cmd`.
- The suite `test/integration/controllermodule` with the registry and `OPM_TEST_REGISTRY_FORCE=1`, inside `task dev:test`: `ok github.com/open-platform-model/opm-controller/test/integration/controllermodule`. The whole `task dev:test` exited 0, with 20 packages `ok` and none failed.
- `task check:commit`: `0 issues.` and `Totals: 62 passed, 0 failed (62 items)`.
- `task controller-module:manifest` into a file, then the two scripts (the code writer of S1 ran them; the file has the sha256 `7bc95d6d...a12d` of the table above, which the build session read itself):
  - `manifest-order.sh`: `the Namespace and 4 CRDs come before every namespaced object (22 objects)`
  - `manifest-image.sh`: `the controller runs ghcr.io/open-platform-model/opm-controller:v1.0.0-beta.10` at the digest `sha256:fb00c6414044055ed1ba09d41967c8366a950fbea3684d82b83258c1dc87adaa`
- `task workflows:scan`: `No findings to report. Good job! (1 ignored, 18 suppressed)`. The same line as on the commit before S2.
- `task cascade:wiring:check`, which the repo guide asks for after a workflow edit: `cascade wiring: ok`. The run was offline, so the copy was not compared with the org repo.
- `go mod tidy -diff` prints nothing. `go.mod` moved one line: `go.yaml.in/yaml/v3 v3.0.5` from the indirect block to the direct block. `go.sum` did not change.

## What no test and no local run shows

- The job "Install manifest on a fresh cluster" has not run on the built code. It needs GitHub Actions and a kind cluster, and the build commits are not pushed. It runs for the first time when the branch is pushed after the result gate. The change touches `hack/controller-module/` and the workflow file, so the job starts on that push.
- The render step of the `module-manifest` job of `release.yml` runs for the first time at the next release of the controller module. The plan records that as not proven by a test.
- Four points of the two workflows have no test. The build session read the diff for each one, and each one is in place: `CUE_REGISTRY` takes the place of `OPM_REGISTRY` in `controller-module.yml` and in the `module-manifest` job; neither of the two jobs installs the opm cli; `KUBECONFIG: /nonexistent` is gone from both render steps; the `module-manifest` job keeps its Go setup with no Actions cache and its GHCR login. The diff of `release.yml` has hunks only in the `module-manifest` job and in the comment directly above it.

## Assumptions of the writers

Each line gives the question and the choice.

Test writer of S1:

- What is the entry function of the command? `run(ctx, args, stdout, stderr) int` in the package `main`, with `args` without the program name. The interface sheet names none.
- Where does a cluster-scoped object stand among objects of one weight? First: its namespace is empty, and the order is by namespace.
- How is the golden file made? By hand from the spec, in the form of the published `install.yaml`. Its form was checked once with a scratch program on the YAML library, outside the repo. It holds 13 objects, so that each sort key decides at least once.
- How is "Module debug values are not used" proven? A scratch copy of the module declares `debugValues: replicas: 3`. The spec checks that each Deployment has one replica, and that the objects equal the suite's render of the unchanged module.
- How does "apart from the value of the managed-by label" work? The value is replaced on both sides only where the label exists, so a missing label still shows.
- Which tool does the spec on the order check and the image check need? `yq`, which the two scripts need already. Without it the spec skips, and it fails where the registry is forced.

Code writer of S1:

- How long do the files of the generated platform live? Until the render ends. `Render` removes the folder after it.
- How does the kernel get the registry? `Render` passes the value of `CUE_REGISTRY` to the kernel and to the platform generator.
- What does `--version` with a leading `v` do? At the build the `v` was cut off. The fix round below removed that: the version is taken as given. The major of the module path is the first part of the version.
- What does the command do with a flag error or a stray argument? Exit code 1 and one message on standard error.
- Does `Write` keep the order of two objects with equal keys? Yes, the sort is stable.

Test writer of S2:

- How does the test find a job and a step? By the display name of the job and the name of the step, as the interface sheet gives them. A rename fails the test.
- What counts as a call of the renderer? One command line, with joined continuation lines, that runs `go run ./hack/controller-module/manifest/cmd`, with no `TOOLS` in the line or in the working directory of the step. A render step holds no line that calls `opm`.
- Which forms of `--version` pass? The option followed by the shell variable `MODULE_VERSION`, quoted or not. A workflow template expression fails.
- How does the test decide whether a path starts the job? It reads the trigger paths as GitHub does, so any correct form of the patterns passes and a catch-all fails. It also checks that the job has no condition.
- Does the search for `opm module build` skip comments? No. So the comment on `packages: read` in the `module-manifest` job was reworded too.

Code writer of S2:

- How does the release render step find the values file? By the default of the command, from the root of the checked-out tag. The step passes `--version` only.
- What is the install step of the pull request job called now? "Install kind".

Docs writer:

- Does `references/release-cascade.md` need a note that one workflow no longer installs the cli? No. It says "every workflow that installs the opm CLI", which holds for any set.
- Do the `OPM_REGISTRY` lines that stay in the docs change? No. Each one is about the cli's own steps, the controller binary or the fixtures.

## Guard tests

Three tests of S2 pass before the code by design. Each guards a part of the scenario "Fixed script runs against the tag" that held before the change and must stay. The test writer broke the covered workflow line for one run of each, and each test failed on its own assertion.

- `TestReleaseWorkflow_ManifestJobChecksOutTheTag`: the `module-manifest` job checks out the module release tag.
- `TestReleaseWorkflow_ChecksOfTheManifestAreMainsScripts`: the order check and the image check keep the `${TOOLS}` prefix, so a recovery run uses the scripts of `main`.
- `TestReleaseWorkflow_ReleaseGateAndCLIAreTheTags`: the release gate and the opm cli of the publish job are the tag's.

## Bugs, disputed tests, failed checks and stops

- Disputed tests: none.
- Bugs fixed: one, in code that was not yet committed. The first form of `Render` removed the folder of the generated platform before the render read it, and `task controller-module:manifest` failed on a missing `cue.mod/module.cue`. The code writer of S1 moved the removal after the render.
- Bugs left: none reported.
- Fix slices: none.
- Leads: none from the build.
- Base failures and checkout failures: none. Before the first slice `task dev:test` and `task check:commit` both passed on the plan commit.
- Failed checks: none in the build session. Inside the code writer of S1, the first run of `task check:commit` reported one line over the length limit, which the writer wrapped before its report.
- The red check held in both slices at the first test writer: six tests of S1 red on the stub's "not implemented", four tests of S2 red on an assertion, three guards.
- The test lock held in both slices.
- Stops: none.

## How the commands ran

`task dev:test` and `task check:commit` ran as `i2c.yaml` gives them. The shell of the runs held three things, none of which leaves a part out or changes a result:

- `OPM_TEST_REGISTRY_FORCE=1` at the two code commits, so that a skipped registry spec fails, as the Done when line of S1 asks. The run before the first slice was without it.
- zizmor 1.33.1, installed by `task workflows:scan:install` into a scratch folder, on `PATH` for `task workflows:scan`.
- A golangci-lint 2.11.4 stood first on `PATH`, as the brief of the build asked. It took no part in the check: `task dev:lint` installs the version that `.golangci-lint-version` names into `bin/`, builds the plugin binary from it and runs that one.

The linter that ran at both code commits was `v2.14.0-custom-gcl`, built with go1.27.5 by the task itself: the version that `.golangci-lint-version` and the custom-gcl config name, with the logcheck plugin. The Go of the machine ran (1.27.5), and `GOTOOLCHAIN` was not set.

## Choices of the build session

- Task 2.7 said "Name the result in the pull request body" at the time of the build. The session added one paragraph with the result of the compare to the body of the draft, and one sentence that says that the build commits follow after the result review. The draft stays a draft on the plan commit. The body is written again at Ship for the built diff. The fix round below removed that sentence from the task, because the verify rules of the repo allow no task for a pull request. The paragraph in the body is true and stays.
- The constitution names one commit per section as the default. The build made a tests commit and a code commit per slice, as the apply guidance of `openspec/config.yaml` says for a build by slices. The pull request is squashed, so one commit reaches `main`.
- The docs writer changed nothing. The session checked that with a search of its own over the tracked docs outside `openspec/` for `opm module build`, `.opm-cli-version`, the cluster job, the manifest job and who renders `install.yaml`. It found no sentence that the change made false. `modules/opm_controller/README.md` keeps its `opm module build` line by the design.

## The owner's standing answers

The owner's four answers of 2026-12-12 for the builds of this road hold here, by the owner's word of 2026-12-13 that they hold for every remaining change: a branch commit whose scope the repo guide does not list is kept; a branch commit with no scope is kept; one more fix round runs without a question when verify holds only text findings; text findings that are left after it are fixed in one commit and go to the result review. The build needed none of them. Verify applies them where a finding fits.

The owner allowed `go.yaml.in/yaml/v3` as a direct dependency on 2026-12-13, at the version the repo had.

## Docs

No doc changed in the docs pass, so the build has no docs commit. The two docs that the plan names were written in the slices: the row of `task controller-module:manifest` in `AGENTS.md` (S1) and the bullet on the install manifest in `references/release-units.md` (S2).

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules

Check command: task check:commit, passed at both code commits (`0 issues.`, `Totals: 62 passed, 0 failed (62 items)`); not run at the two tests commits

## Fix round

The first verify pass ran on `c13dfee4`, with `Base: main` read as `origin/main` (`f7d32cef`). Its checks passed: `task dev:test` (exit 0, 20 packages, none failed), `task check:commit` (`0 issues.`, `Totals: 62 passed, 0 failed (62 items)`), the test lock (the block printed no line), the code review (no breach of a written standard, no commit message that breaks a commit rule) and the cleanliness check (no dead code detected). It held three findings. The session checked each one against the files before it sorted it. None needed a test first, none needed the owner, and none is about a past commit, so the round put no question to the owner and has no record line.

### Findings

- Unasked behaviour, from the check for unasked work of `openspec/verify.md`. The option `--version` took a version with a leading `v`: the function `acquire` in `hack/controller-module/manifest/manifest.go` cut it off. No requirement, scenario or task asks for that, and the release passes a bare `X.Y.Z`. Route: fix. Outcome: `acquire` takes the version as it is given. The comment of `Source.Version` and the help text of the option say `X.Y.Z`. A version with a leading `v` now ends with exit code 1, one message on standard error and nothing on standard output. The cut of the `v` from the catalog pins in the platform generator is another thing and stays: the module file writes those versions with a `v`.
- A task for a pull request, from the task hygiene rule of `openspec/verify.md` and the tasks rules of `openspec/config.yaml`. Task 2.7 held the sentence "Name the result in the pull request body." Route: fix. Outcome: that one sentence is removed from `tasks.md`. The rest of the task, its number and its ticked box stay. This edits one line of the plan that the owner approved, by the written rule of the repo, and it changes nothing that was built. No other task or Done when line of the change folder is a delivery step.
- A doc that the change made incomplete, from the docs check. `references/testing-and-lint.md` lists what the suite `test/integration/controllermodule` needs, and left out `yq`, which the new spec on the order check and the image check needs. Route: fix. Outcome: the list names mikefarah `yq` v4. No other doc holds that list.

### Commits of the round

- `60bca96f` ci(controller-module): apply the verify findings on the renderer

### Checks of the round

- The test files equal the commit that the code writer started from (`c13dfee4`): the check printed no line.
- `task dev:test` with `OPM_TEST_REGISTRY_FORCE=1`: exit 0, 20 packages `ok`, none failed.
- `task check:commit`: `0 issues.` and `Totals: 62 passed, 0 failed (62 items)`. Inside the code writer, the first run reported one line over the length limit in the help text, which the writer shortened before its report.
- `openspec validate manifest-by-own-kernel --strict`: the change is valid.
- The manifest keeps its bytes after the fix. The session rendered both sources again and compared each with the file that the cli wrote in the compare of the build: the module directory (`7bc95d6d4657d5beb2957c8f45d5e1636b1c4cce606b88be2514c46c8363a12d`), the published version 0.1.2 (`fe111d899272d899b7f265b0a3f4df53a3230bfa8ab812f10968aebaf9aa798a`) and the release asset of 0.1.2. Each compare gave equal bytes.

### Leads of the first pass

These cite no written rule. They are for the owner, and the round changed none of them.

- The command with `-h` or `--help` prints `manifest: flag: help requested`, with no usage text, and exits with code 1.
- The renderer and the helper of the integration suite both generate a platform from the pins of the module. The design accepts it, and a spec compares their objects.
- The `main` package stands in a folder named `cmd`, so a plain `go build` names the binary `cmd`. The design chose the path.
- A `--version` value that is no version gives the registry's own error, which names a module path that the user did not write.
- In the added requirement of the delta spec, the first scenario heading follows the body with no empty line. The validation passes.
- Some helpers of the renderer return an error without their own context. `Render` adds the context one level up. The removal of the scratch folder of the platform drops its error.
- The verify pass named one gap as a suggestion: the render of a published version has no test. The plan records that gap, and the compare of the build and of this round covers the call by hand.

Not verified by the first pass or by this round: the job "Install manifest on a fresh cluster" on the built code, and the first real run of the `module-manifest` job. Both need GitHub Actions, and the build commits are not pushed.

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules

Check command: task check:commit, passed at the fix commit (`0 issues.`, `Totals: 62 passed, 0 failed (62 items)`)

## Fix round

The second verify pass ran on `948ef665`, with `Base: main` read as `origin/main` (`f7d32cef`). It found nothing in this change. Its one run of `task dev:test` failed in the reconcile suite, in a spec that the change does not touch: "PersistentVolumeClaims of a ModuleInstance prunes a stale claim when spec.dataPolicy is Delete", in its cleanup at `test/integration/reconcile/claims_test.go:408`, with a 409 Conflict on the update of the claim `cpd-data`.

The default branch has the same failure. On a detached worktree of `origin/main` (`f7d32cef`), the claims specs alone failed once in 14 runs, with the same spec and the same error line. On the built code, `task dev:test` failed once in nine full runs. The cleanup helper `removeClaims` reads the claim and then updates it with no retry on a conflict.

The owner answered on 2026-12-13: keep it out of this change, and report it as a bug. The bug is open-platform-model/opm-controller#360. The round changed no code and no test.

### Answers

- Answer: base | f7d32cefb4074c29dd502ae560dd080784ac44e7 | keep | test/integration/reconcile claims_test.go:408 prunes a stale claim, 409 Conflict on the cleanup update of cpd-data | 2026-12-13T19:30Z

## Fix round

This round is the owner's feedback at the result gate. The result review showed the owner the diff of the working branch at `05f8ab1e`. The session that applied the gate reports that the verify pass on that commit held no finding. The owner's verdict was to send feedback, with one comment, on `hack/controller-module/manifest/manifest.go`, lines 150 to 210, the function `platformFromPins`. The comment, word for word:

> Why are the so many separate IF statements in this method?
> Can you come up with a more easily readable layout?

A change to code at the result gate is a finding, so it went through one fix round: one fresh code writer, no test first, no question to the owner.

### Finding

- The layout of `platformFromPins`. The function did eight things in a row, each with its own error check, and it called the removal of its scratch folder by hand before two of its returns. Route: fix. Outcome: the function is now a short list of five named steps, and each step is a small helper of the same file that holds its own error handling:
  - `readModFile`: reads and parses the module file of the module, from the overlay or from the disk.
  - `catalogEntries`: one enabled entry for each catalog that the module pins, sorted by path.
  - `closureRoots`: the roots of the dependency closure, with the core pin where the module has one.
  - `platformFiles`: resolves the closure in the registry and generates the files of the platform.
  - `acquirePlatform`: writes the files to a scratch folder and acquires the platform from it.
- No behaviour changed: the same entries, roots, registry settings, generator input, folder prefix and calls, in the same order. No exported name is new, no dependency changed, and no other function of the file changed.
- What a caller can see: the text of an error. Each helper now gives its error its own context ("reading the module file", "opening the registry", "resolving the dependency closure", "building the platform files", "creating the scratch folder", "writing the platform files", "acquiring the platform"). `Render` still adds "generating the platform" around them. This closes the lead of the first verify pass on errors without context.
- The scratch folder has one owner now. `acquirePlatform` removes the folder itself when a step fails after the folder exists, through one deferred guard, and it hands the removal to the caller only on success. The removal still drops its own error: it is a best-effort removal of a scratch folder.

### Commits of the round

- `248285e0` ci(controller-module): split the platform step of the renderer

### Checks of the round

- The test files equal the commit that the code writer started from (`05f8ab1e`): the check printed no line. The diff of the round holds one file, and every changed line lies in `platformFromPins` and its helpers.
- The manifest keeps its bytes. The session rendered both sources again after the change: the module directory has the sha256 `7bc95d6d4657d5beb2957c8f45d5e1636b1c4cce606b88be2514c46c8363a12d` and the published version 0.1.2 has `fe111d899272d899b7f265b0a3f4df53a3230bfa8ab812f10968aebaf9aa798a`. Each file equals, byte for byte, the file that the cli `v1.0.0-beta.14` wrote in the compare of the build, and the second one equals the release asset of `opm_controller-v0.1.2`.
- The removal of the scratch folder, by a run and not only by a read. The session ran the real `acquirePlatform` once with a throwaway probe, with files that make the write fail and with files that make the acquire fail. Each run returned the error of its step, and the private temp folder held no entry after it. The probe was deleted after the run and is in no commit. The two renders left no scratch folder either. A directory that holds no module still ends with exit code 1, one line on standard error and nothing on standard output.
- `task dev:test` with `OPM_TEST_REGISTRY_FORCE=1`: exit 0, 20 packages `ok`, none failed. The reconcile failure that the record above answers did not show in this run.
- `task check:commit`: `0 issues.` and `Totals: 62 passed, 0 failed (62 items)`.
- `go mod tidy -diff` prints nothing.

### The verify pass after the round

One pass on `62d757b0`. It held one finding, on text only, and nothing on the code of the round.

- The task list had no gates task. The repo's rule for a task list asks for the validation gates (`task dev:fmt dev:vet dev:lint dev:test`) in every section. Neither section of `tasks.md` had such a task. The gap came in with the plan, and the three earlier passes did not name it. Route: the session fixes text itself, by the owner's standing answer for text-only findings. Outcome: each section ends with a ticked gates task (1.9 and 2.8). The session ran the four gates on `62d757b0` before it ticked them: exit 0, 20 packages `ok`, none failed, `0 issues.`. No further verify pass ran after this text fix.
- Two suggestions stand: no test renders a published version (the plan accepts it, and the compare was done by hand), and the delta spec says "module publish job" where the render runs in the `module-manifest` job.

### How the round ran

The code writer left one shell command hanging in the worktree: an early try to rewrite the file from a script, which waited for input that never came. Its script had not run. When the wait ended, it would have written `manifest.go` again at an unknown later time. The session stopped that shell before its checks, the shell first and then its waiting child, and checked that the file had the same sha256 before and after. The writer had made its edit another way, and the committed file is the one that every check of this round read.

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules

Check command: task check:commit, passed at the commit of the round (`0 issues.`, `Totals: 62 passed, 0 failed (62 items)`)
