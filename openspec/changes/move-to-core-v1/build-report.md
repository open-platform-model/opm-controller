# Build report: move-to-core-v1

Base: main

The local branch `main` of the build's checkout was behind `origin/main` (`377f3a22`), so every range of the build used `origin/main`.

The build ran in two runs of one session. The first run built slice S1 and stopped on purpose: the parent session asked for a stop after S1, because slice S2 pins a commit of the org workflow repo that did not exist yet. That run committed an earlier form of this report (`046218c7`), for S1 only. The second run resumed at slice S2, step (a), after the partner change merged as `cfb13749` on the `main` of the org workflow repo. Before S2 started, the session compared the four checksums that `cfb13749` records for this repo with the tree, and all four were equal. The branch was not behind `origin/main`, so no merge ran. This report covers the whole build.

## Slices and commits

| Slice | Commit | Title | Role |
| --- | --- | --- | --- |
| S1 | `db7e8f29` | `test(controller): move the kernel and cascade tests to core 1` | tests commit |
| S1 | `2b92fb15` | `test(fixtures): move the fixtures to core 1.2.0 and catalog 4.9.0` | tests commit (the fixtures) |
| S1 | `2d88706a` | `test(controller): derive the login test versions from the fixture` | tests commit (dispute correction) |
| S1 | `7f676d8e` | `feat(controller)!: build the controller on core 1.2.0` | code commit |
| S1 | `046218c7` | `docs(openspec): record the build of slice 1 of move-to-core-v1` | the report of the stop after S1 |
| S2 | `9c7f01a9` | `test(cascade): check the recorded cascade files at the pinned commit` | tests commit |
| S2 | `60c672dd` | `ci(deps): pin the cascade to .github cfb1374` | code commit |

The docs commit: `651d841d`, `docs(cascade): count seven references and the recorded files check`. It changed `references/release-cascade.md` (seven cascade references in six workflow files, with `cite-lint.yml` in the list; the full set checks the checksums recorded at the pin) and `references/testing-and-lint.md` (one bullet on the full set of the cascade suite).

## Decisions of the build session

- **The fixtures have a tests commit of their own.** The test-file patterns of the repo include `test/**` and `**/testdata/**`. Tasks 1.6, 1.7, 1.9, 1.10 and 1.11 and the fixtures part of 1.14 change files under `test/fixtures/`, and they need the code of the slice first (the cascade scripts). So the code step of S1 ran in two parts with fresh writers, as the library build of the same road did. After the first part, the session checked every changed line under `test/` by a script: import lines of the core path, core keys and their versions, catalog pins, fixture versions in `identity/` and `moduleinstance.yaml`, `CatalogVersion()`, header comments that name the core path, and the fixtures README. It committed those 44 files with the trailer of the slice. The second part worked under the test lock against the newest tests commit.
- **The first tests commit holds the test part of the cascade patch.** The test writer applied the patch with `git apply --include` for `.tasks/cascade/test.sh` and the two `testdata` files; the code writer applied the rest. The six sha256 values of the design hold.
- **The session ran task 1.11 itself.** The briefs of the writers forbid every publish. The session started its own registry, seeded it and ran `task examples:consumers FIX=1`, then the two checks of the task. It wrote no file by hand.
- **The local registry.** A registry that this build did not start ran at `localhost:5000`. The build did not use it. In S1 it started its own registry, `registry:2`, as container `52c6fd51a865` (`ctl-move-build-registry`) on `127.0.0.1:5055`, and stopped and removed it after the code commit of S1. In S2 it started a second one as container `59db3b6798ad` (`ctl-move-build-registry-s2`) on `127.0.0.1:5056`, seeded it from the tree, and stopped and removed it after verify. The mixed mapping was `testing.opmodel.dev=localhost:<port>+insecure,opmodel.dev=ghcr.io/open-platform-model,registry.cue.works`. Each seed published 8 fixtures under `testing.opmodel.dev` only.
- **S2 in one tests commit and one code commit.** Task 2.1 added the case R1 to the full set of `.tasks/cascade/test.sh`. `test.sh` matches no test-file pattern, so the test lock of S2 compared it by its path. Task 2.2 moved the seven references to `cfb13749`. `.tasks/cascade/wiring-check.sh` was already a byte copy of the file at `cfb13749` (`cmp` exit 0), so no copy was needed.
- **The red check of S2.** R1 failed naming `.tasks/cascade/pins.sh` and `.tasks/cascade/cascade.sh`: the workflows pinned `70abeb08`, whose recorded checksums are of the files before this change.
- **The scanner.** `task workflows:scan` needs zizmor 1.33.1 on `PATH`. The code writer of S2 installed it with `task workflows:scan:install` into a scratch folder (checksum checked) and put that folder first on `PATH`.
- **The red check of S1.** `required_values_test.go` failed with `cannot find module providing package opmodel.dev/core@v1`: the module text was on core 1 and the kernel was still on core 2. The session took that as the right reason, as the library build did. The backup acceptance spec failed at its premise (the fixture was still on core 2). The skew specs and the generation-defect spec failed at their assertions, because `CatalogVersion()` was still `4.8.0`. The offline cascade suite failed with `catalog v4.8.0 pins no opmodel.dev/core@v2`.
- **Guard tests.** The made core literals of the two `warnings_test.go` files and of the three `transformerregistration_*_test.go` files passed before the code. They guard the behaviour of build compatibility, contracts and warnings on made values, which stays. No break check ran for them: each is an existing test whose assertions did not change, only its made values.
- **The dispute ruling.** The ruling rests on a written rule of the repo, `references/fixtures.md` ("never a literal"), because no requirement of `openspec/specs` covers the disputed spec. The method sends a dispute that the spec does not settle to the owner. The session took the written rule of the repo as the settling text and did not ask. The owner sees it here.
- **The test command.** It ran as `task dev:test TEST_CUE_REGISTRY=<the mixed mapping>` with `OPM_TEST_REGISTRY_FORCE=1` and `OPM_TEST_CATALOG_PATH=opmodel.dev/catalogs/opm@v4` exported, as tasks 1.12 and 1.15 and `references/fixtures.md` give it for the seeded tier.

## Disputed tests

- `test/integration/reconcile/registry_login_test.go`, "Registry logins from DOCKER_CONFIG keeps the old login until a pull fails (rotation needs a restart)". It is a test from `main`, not one of this change. It published the provider catalog fixture as the literals `v0.1.2` to `v0.1.4`, and it took `v0.1.2` as a version that the cache does not hold. Task 1.9 moved the provider fixture to `0.1.2`, so the pull came from the cache and the spec failed every time: `the shared client keeps the login it read when it was built`, `Expected <[]string | len:0, cap:0>: nil to equal ... ["opm"]`. Ruling of a fresh test writer: the repo backs the code writer (`references/fixtures.md`: "Tests read a fixture's version through the helpers in `test/fixtures/`, never a literal", and "No test holds a fixture version literal"). Correction: the spec takes three versions above the fixture's own version, in commit `2d88706a`. The corrected spec passes.

## Assumptions of the writers

- Test writer. The "different major" spec of build compatibility requires `core@v0` at `v0.9.0` against a platform on `core@v1` at `v1.0.0` (question: which major is a mismatch below major 1). The case of no older build calls a plain `Skip`, not `registrySkip` (question: how a skip holds under `OPM_TEST_REGISTRY_FORCE=1`). The remaining acceptance spec keeps its copy of the backup catalog pinned to `ProvidesSince` and its premise check `Equal(0)` (question: how the spec asserts that the pin is not older than `ProvidesSince`).
- Code writer, part 1. The header comments "core-v2 (opmodel.dev/core@v2)" of the fixture sources follow the import text (question: does the comment follow). The sentence "Renamed from hello-web at the core-v2 crossing" and the README sentence "once `backup` 0.1.0 is on GHCR" stay as history (question: are they still true).
- Dispute writer. The three versions are patch+1 to patch+3 of the fixture's version, parsed with `fmt.Sscanf`, with no new helper in `test/fixtures/` (question: how to derive versions that differ from the fixture's).
- Code writer, part 2. The release-cascade doc gains one bullet: the commit of the org workflow repo also moves with a change of a recorded cascade file. The count of the references stays for S2 (question: which text). The older build of the skew specs is documented as `4.9.0` (question: which value). The record reused the throwaway spec of the trial, outside the repo, so the values compare with the trial (question: which hash method).

- S2 test writer. R1 sits in the full set only, after the offline exit (question: which set holds the case). Every `.github` commit that the workflows name must be one commit, or R1 fails (question: which commit is "the pinned SHA"). R1 fetches `wiring/lib.sh` at the pin with `gh api` (question: how to read the org workflow repo at a commit). R1 reads the files of the working tree (question: which tree).
- S2 code writer. Only the seven pinned references move; the two `ref: main` checkouts of this repo in `module-deps.yml` stay (question: which `ref:` lines are pins). No comment named the old commit (question: do comments need a change).
- Docs writer. "all six" in `references/release-cascade.md` counted references, so it becomes seven references in six files, with `cite-lint.yml` as the reference that the list left out (question: references or files).

## Bugs, fix slices and leads

- Lead, not fixed: the job "Cascade task tests (all scenarios)" in `.github/workflows/cascade-task.yml` runs the full set with no `GH_TOKEN` in its environment, and R1 fetches with `gh api`. The session did not check whether `gh` works there without the variable. The run of that job on the pull request shows it.

## How the pins moved

- Task 1.4: the patch applied in two parts, as above. `cascade.sh` `6ca180637889ce40d88b828da6209513274b8daace8851cb22f302f39729e750`, `pins.sh` `02c0bc4074e6de60b66888219c1f4cf3b128e6810176a2bf9d309409ea3cda51`, `module-pins.sh` `c6825b90cd050eac214c436c209482b0fba23e1747697deaa39c39b193f11097`; `lib.sh`, `classes` and `module-classes` keep their bytes. All equal the table of the design.
- Task 1.5: library `v1.0.0-beta.10` to `v1.0.0-beta.11`; `go mod tidy` also moved `golang.org/x/mod` `v0.41.0` to `v0.42.0`. No `replace` line.
- Task 1.7: `cue mod get` and `cue mod tidy` in the eight fixture directories and `modules/opm_controller`; `cue vet ./...` passed in each. Each holds `opmodel.dev/core@v1` at `v1.2.0`, and the catalog at `v4.9.0` where it pins one.
- Task 1.9: `CASCADE_ALLOW_DIRTY=1 task -x deps:cascade`, resolver of the org workflow repo at `ab6d03ca` (its `origin/main`, by `git archive`): exit 0, no warning. It moved `backup_consumer` and `backup_provider` 0.1.3 to 0.1.4, `hello` 0.0.15 to 0.0.16, `hello_web` 0.1.13 to 0.1.14, `podinfo` 0.1.14 to 0.1.15, `redis` 0.1.17 to 0.1.18, the provider catalog 0.1.1 to 0.1.2, the sample Platform and `CatalogVersion()` to `4.9.0`, and the sample ModuleInstance to `v0.0.16`. A second run exited 3, and `task -x deps:cascade:module` exited 3.
- Task 1.10: `opm catalog version set 0.1.1` with cli `v1.0.0-beta.14`, built from its tag into a scratch folder; the claim in `backup_provider` names `0.1.1`.
- Task 1.11: `task examples:seed` exit 0 (8 fixtures into the build's own registry); `task examples:consumers FIX=1` exit 0 (the four modulepackage module files move to core `v1.2.0`); `task examples:consumers` exit 0; `task examples:check` exit 0.
- No pin was edited by hand. `hack/testdata/controller-module-release-check/module/cue.mod/module.cue` stays on core 2 and is the only tracked module file that names it; `.cascade-frozen` lists it.

## The record

`evidence/01-controller-on-core-v1/built-branch.md`: `origin/main` `377f3a22` (library `v1.0.0-beta.10`, core `v2.0.0-beta.4`, catalog `v4.8.0`) and the built branch (library `v1.0.0-beta.11`, core `v1.2.0`, catalog `v4.9.0`) render the same bytes for the five modules, equal to the values of the trial. The install manifest has the sha256 `7bc95d6d4657d5beb2957c8f45d5e1636b1c4cce606b88be2514c46c8363a12d` on both.

## Checks

Each check ran alone, and the session read its exit code.

- Before the first slice: `task check:commit` exit 0 (`Totals: 62 passed, 0 failed`); `task dev:test` with `OPM_TEST_REGISTRY_FORCE=1` on the GHCR mapping exit 0, every package ok.
- Test lock after the code step of S1: no test file differs from `2d88706a`. Test lock after the code step of S2: no test file and not `.tasks/cascade/test.sh` differs from `9c7f01a9`.
- Task 1.12 (code writer): `go test` of every package but e2e against the build's registry: exit 0. `test/integration/reconcile`: 199 passed, 4 skipped. Skips: the three skew specs and the generation-defect spec, each "no catalog build older than 4.9.0 exists to skew against", and the old skip in `status_tracking_test.go` ("owned by the add-cross-namespace-source-grants change").
- Task 1.15 (code writer): `task dev:fmt` exit 0, `task dev:vet` exit 0, `task dev:lint` exit 0 (`0 issues.`), `task dev:test` against the build's registry exit 0, `CASCADE_TEST_SET=offline task -x deps:cascade:test` exit 0 (17 of 17), `task cascade:wiring:check` exit 0, `task controller-module:release-check:test` exit 0, `task docs:bundle:check` exit 0 (`opm-controller OK (10 pages)`).
- At the code commit of S1 (session): `task dev:test` against the build's registry exit 0, every package ok; `task check:commit` exit 0 (`0 issues.`, `Totals: 62 passed, 0 failed`).
- S2, task 2.2 (code writer): `task cascade:wiring:check` exit 0 (`cascade wiring: ok, .github cfb13749baf23b65deeedc1331f68d22231c42ea (.github main)`); `task workflows:scan` exit 0 (`No findings to report.`), after the install of the pinned zizmor.
- S2, task 2.3 (code writer): `task dev:fmt`, `task dev:vet`, `task dev:lint` (`0 issues.`) and `task dev:test` against the build's second registry, each exit 0; `task deps:release-check` exit 0 (`release-pin-check: ok`); `CASCADE_TEST_SET=offline task -x deps:cascade:test` exit 0, no FAIL.
- The full set of the cascade suite, `task -x deps:cascade:test`: run 1, with no `CASCADE_RESOLVER_REAL`, exit 0: PASS for the four pre-checks, S1, S3, S3b, S6, S7, S8, S9, S11, S12, M1 to M5, R1 ("the pinned commit records the tree's cascade files"), S2, S4 and S10; `SKIP S5: CASCADE_RESOLVER_REAL is not set`. Run 2, with `CASCADE_RESOLVER_REAL` on the resolver of `cfb13749`, exit 0: the same PASS lines, S5 passes, M5 checks its title, no SKIP and no FAIL.
- At the code commit of S2 (session): `task dev:test` against the second registry exit 0, all 20 packages ok; `task check:commit` exit 0 (`0 issues.`, `Totals: 62 passed, 0 failed`).
- After the docs commit (session): `task dev:test` against the second registry exit 0, all 20 packages ok; `task check:commit` exit 0.
- Failed checks: the first code writer of part 2 stopped at task 1.12 on the disputed test above. No red check, test lock or check command failed. The two specs of `test/integration/reconcile` that fail now and then (open-platform-model/opm-controller#356) did not fail in any run.
- golangci-lint: the repo's own task built `v2.14.0-custom-gcl` with Go 1.27.5 into `bin/`. `GOTOOLCHAIN` was not set.

Project rules: i2c.yaml repo.rules.commit, i2c.yaml repo.rules.release, AGENTS.md ## Text rules

Check command: `task check:commit`, exit 0 at each code commit and at the docs commit

## Stops of the build

- After S1, on purpose: the parent session asked for it, because S2 waited for the partner change in the org workflow repo. The build resumed at S2, step (a), in the same session, after the parent session named `cfb13749`. This report holds the assumptions, failed checks and the disputed test of both runs.

### Answers

None.

## Fix round

Base: main (every range used `origin/main`, `377f3a22`).

The first verify pass, on `4935c71a`, held three docs findings, two warnings of OpenSpec's comparison, and two findings of the code review on past commits. The second local registry of the build (`localhost:5056`) served the test command of this round.

### Findings, routes and outcomes

- **D1** (docs check), Fix: `references/release-cascade.md` said that a `.github` change reaches this repo "only through" a pin pull request, against the line above it and the requirement "All seven cascade references carry the same SHA". Outcome: the sentence names both ways.
- **D2** (docs check), Fix: `docs/site/start/install-the-controller.md` asked for "a published build of the opm catalog". Outcome: it asks for `4.9.0` or later and names the two errors of an older build.
- **D3** (docs check), Fix: `references/fixtures.md` said that `OPM_TEST_SKEWED_CATALOG_VERSION` overrides the older build of all four specs. Outcome: it names the three skew specs, and says that the generation-defect spec uses the constant `4.9.0`.
- **W1** (OpenSpec comparison), Test first: the case R1 of the cascade suite fetched the recorded files with `gh api`, and the CI job of the full set holds no `GH_TOKEN`. Outcome: R1 reads `wiring/lib.sh` at the pin with an unauthenticated `curl` of the public org workflow repo; no workflow gets a token. With `gh` unable to log in, R1 failed before the change (`could not fetch wiring/lib.sh at cfb13749...`) and passes after it.
- **W2** (OpenSpec comparison), Test first: the backup acceptance spec asserted its pin premise only on the copy that it pins itself. Outcome: the spec also asserts the core pin of the `backup` fixture tree itself. Break check: with the fixture pin at `v1.1.0` for one run, the spec failed with `premise: the backup fixture tree pins core v1.1.0, older than ProvidesSince 1.2.0`; the pin was restored byte for byte, and the spec passes. The same commit corrects the doc comment of `renderBackupClaim`, which still spoke of two specs (suggestion S2 of the comparison).
- **CR1** (code review), Past commit: `7f676d8e` carries the shipped bumps (`go.mod`, `modules/opm_controller/cue.mod/module.cue`) and the test bumps of `config/samples` in one commit. Answer: keep, by the owner's standing answer of 2026-12-13 on branch commits that mix pin classes ("Keep them, here and for the same finding in the later V1 changes"). The squashed title `feat!` releases either way. Record below.
- **CR2** (code review), Past commit, open: the titles of `db7e8f29` and `2d88706a` say what the commit does, not what the tests cover, as `repo.rules.commit.tests_commit` asks. No standing answer of the owner covers the wording of a tests commit title, so the finding is with the owner, and this round writes no record for it.

### Commits of the round

- `3c4a0800`, `test(cascade): cover the tokenless pin fetch and the backup core pin` (tests commit, `Tests-For: verify`).
- `57b7280c`, `docs: name catalog 4.9.0 and correct the pin and skew notes` (the fix).

### Checks of the round

- Test lock against `3c4a0800`: no test file and not `.tasks/cascade/test.sh` differs.
- `task dev:test` against the second registry, with `OPM_TEST_REGISTRY_FORCE=1` and `OPM_TEST_CATALOG_PATH` exported: exit 0, all 20 packages ok.
- `task check:commit` before the fix commit: exit 0 (`0 issues.`, `Totals: 62 passed, 0 failed`). `task docs:bundle:check` (code writer): exit 0.

### Leads of the first pass

The leads and suggestions S1 and S3 of the first verify pass stay as leads: the `.cascade-frozen` entry for a module file that no tool resolves, the duplicated skip guard and its literal in two test files, the duplicated docs of the skew specs and of the module-pin exception, the core key literal in four cascade scripts, the `Sscanf` parse that drops a prerelease part, the layout of `wiring/lib.sh` that R1 reads, the R1 regex for `ref:` lines, two gaps of the install page, the indirect cover of "The default schema is on core major 1", and the alias `r1_sha=$r1_pins`.

### Answers

- Answer: past | 7f676d8e116b30c910cffb61a7b03f8c9f3df309 | keep | shipped bump and test bumps of config/samples in one commit, owner's standing answer of 2026-12-13 on mixed pin classes | 2026-12-14T10:31Z
- Answer: past | 57b7280c7e72a6dad9817a7d64ab1550f885ef16 | keep | commit has no scope, owner's standing answer of 2026-12-12 on branch commits with no scope | 2026-12-14T10:38Z

### The second verify pass

The second pass, on `a27a502b`, held no CRITICAL and no WARNING; the test command, the check command and the test lock passed. Its findings, all with the owner or the parent session:

- Text, not fixed in this round (the owner's standing answer leaves leftover text to the parent session): `references/testing-and-lint.md:31` and the header of `.tasks/cascade/test.sh:10` still say that the full set needs or uses `gh`; R1 now fetches with `curl`.
- Past commits with no standing answer, open: `18fe9be0` (title of 74 characters, over the limit), the merge commit `dfeeb739` (git's default merge text, not in the `type(scope): description` form), and the tests commit titles of `db7e8f29` and `2d88706a` (they say what the commit does, not what the tests cover).
- Answered: the mixed pin classes of `7f676d8e`, and the commit `57b7280c` with no scope (the record above, written after the second pass).

### After the second pass

The session that runs the road corrected the two text lines in `8ca024d1`: `references/testing-and-lint.md` and the header of `.tasks/cascade/test.sh` now say that the check of the recorded files fetches with `curl` and needs no GitHub token. No verify pass ran after it, by the owner's standing answer for text that is left after the round.

Checks after the correction: the full set of `task -x deps:cascade:test` with exit 0 (22 PASS, among them R1; S5 skipped, because no real resolver was named), and `task check:commit` with exit 0 (`0 issues.`, `Totals: 62 passed, 0 failed`). The test command was not run again: the commit changes one comment of a shell script and one line of a reference file.

The three findings on past commits with no standing answer went to the owner at the result review. The owner answered in the Plannotator Inbox on 2026-12-14: "Keep them, here and for the same findings in the later V1 changes".

- Answer: past | 18fe9be046b143d108f5b1353b446467f966e09b | keep | its title has 74 characters, and the rule asks for under 72 | 2026-12-14T10:44Z
- Answer: past | dfeeb739a9c3f087d14f880e1b0491331eb89c20 | keep | git's default message on the merge of origin/main into the branch, not the type(scope) form | 2026-12-14T10:44Z
- Answer: past | db7e8f291c081fb356192da39521c527d75cee61 | keep | the tests commit title says what the commit does, not what the tests cover | 2026-12-14T10:44Z
- Answer: past | 2d88706a81b1f2fd54249eba769eee138d81d721 | keep | the tests commit title says what the commit does, not what the tests cover | 2026-12-14T10:44Z
