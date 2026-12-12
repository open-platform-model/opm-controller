# Build report: harden-ci-workflows

Base: main

Working branch: `harden-ci-workflows`. Every range of this build was read against `origin/main` (`55ca83e6`), because the local `main` of the worktree is one commit behind it. Nothing of the build is pushed: the remote branch holds only the two plan commits (`45b3d417`, `e241bba8`).

## Slices and commits

- S1: The scan task, its config and its tests
  - `25c0a82b` test(workflows): cover the workflow scan, its install and its config (tests commit, `Tests-For: S1`)
  - `3679eeda` ci(workflows): add the pinned workflow scan with its config and tests
- S2: No checkout stores a credential, and the bot jobs push through a push target
  - `1cd7f626` test(workflows): cover credential-free checkouts and the push target (tests commit, `Tests-For: S2`)
  - `4613337c` ci(workflows): store no checkout credential and add a bot push target
- S3: Each release App token names its permissions
  - `d7ce20df` test(workflows): cover the permissions of the release App tokens (tests commit, `Tests-For: S3`)
  - `fa64e5be` ci(workflows): name the permissions of each release App token
- S4: A controller release starts the module image run by dispatch
  - `1bda2c9d` test(workflows): cover the dispatch of the module image run (tests commit, `Tests-For: S4`)
  - `d55aac55` ci(workflows): start the module image run by dispatch from a release
- S5: The fixes that the scan does not see
  - `78795967` test(workflows): cover image digests and the linter plugin version (tests commit, `Tests-For: S5`)
  - `e328d13f` ci(workflows): name images by digest and the lint plugin by version
- S6: The repository passes the scan, and CI holds it there
  - `ff0d57a5` test(workflows): cover the clean repository scan and its lint step (tests commit, `Tests-For: S6`)
  - `c033ec49` ci(workflows): scan the repository in the lint job and fix the rest

The scope `workflows` is the choice of the build session. The repo guide lists no scopes. The owner's standing answer of 2026-12-12 on commit scopes that the repo guide does not list ("Keep them, in all seven changes") covers it; a record line is written only if verify reports such a commit.

## The repair of the module image job (S4)

The job `module-image-pr` of `release.yml` is built as the design gives it. The job block of `design.md`, parsed, equals the built job key for key and value for value. The job holds the keys `name`, `needs`, `if`, `runs-on`, `timeout-minutes`, `permissions` and `steps`; its one step holds `name`, `env` and `run`. `module-image.yml` takes only a dispatch. Apart from that job and the removed `workflow_call` trigger, the parsed content of both workflows is the same before and after the slice.

What holds the shape of the job:

- The committed tests refuse every form that the scenario forbids. The build session tried 13 such forms on a scratch copy: one more permission, `permissions: write-all`, a second step, a checkout step, the token from another secret, another workflow in the command, the tag as an expression in the script, another ref, `needs` without `publish-release`, no `if`, a `uses` key on the job, the `workflow_call` trigger back, and `environment: release` on the job. Each one failed a test.
- The tests accept 8 forms that the scenario does not name: a job `container`, job `services`, a job `env`, job `defaults`, a step `shell`, one more step `env` key, `runs-on: self-hosted`, and a step `working-directory`. The built job has none of them. Only review holds the exact key set of the job.
- The wiring check has no rule on this job, apart from "a job that reads no key declares no `environment`". The risk list of the design says "The wiring check and a test hold its shape": the wiring check holds less than that sentence says.

Not shown by any test or local run: that the dispatch with the workflow token and `actions: write` starts a run on GitHub, and that the started run gets the release App key. Both show at the next controller release.

## Image digests and the plugin version (S5)

The three index digests were read again from the registries on 2026-12-12 (read-only, `skopeo inspect --raw` and sha256, cross-checked with `crane digest`), by the build session and by the code writer. Each is an OCI image index with `linux/amd64` and `linux/arm64`, and each equals the value of the plan:

- `registry:2`: `sha256:a3d8aaa63ed8681a604f1dea0aa03f100d5895b6a58ace528858a7b332415373`
- `golang:1.27.3`: `sha256:e519d3b0a5b285e5aa53ab9eef02bc6bbb9cb04608389b743a136a9ce75f0d1e`
- `gcr.io/distroless/static:nonroot`: `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`

`task docker:build` passed: both base images resolved by digest. Every build layer came from the local cache, so the run shows that the digests resolve, not a fresh compile. The newest version of `sigs.k8s.io/logtools` that `go list -m -versions` names is `v0.11.0`.

## Guard tests

- S1, `no-ignore-comment`: guards "No workflow carries an ignore comment". Break: an ignore comment in `test.yml`. Result: the case failed. Restored.
- S2, `no-push-target` (in `hack/controller-module/test-bot-pr.sh`): guards "No push target is set". Break: the create push line of `bot-pr.sh` named `origin`. Result: the case failed. Restored.
- S3, `app-token-this-repository`: guards "No App token reaches another repository". Break: an `owner` input on the App token step of `module-deps.yml`. Result: the case failed. Restored.
- S4, S5 and S6 have no guard test.

## Assumptions

- S1, tests: a refused case needs the audit name and the fixture file in the output. The version case uses 1.32.0 and 1.33.10. The mismatch case needs a logged call of the stand-in `curl`. "Nothing else" in the config compares `.rules` only. The anchor step in the lint job is "Verify the cascade wiring". The script unsets `DIR` and the two pin variables.
- S1, code: the scanner steps stand after "docs-kit pins agree", as the design says.
- S2, tests: the fetch remote refuses a push through a dead push address. The refused case uses a pre-receive hook and wants its message, no pull request call and no branch in either repo. "The App token" is the output `token` of the App token step. `persist-credentials` is compared as text.
- S2, code: the bot jobs need the token only for the push and for `gh`.
- S3, tests: each permission set is bound to its named job. The inputs `client-id` and `private-key` are not tested.
- S3, code: the order of the two inputs is `contents`, then `pull-requests`.
- S4, tests: the token of the dispatch step may be `github.token` or `secrets.GITHUB_TOKEN`. The key readers are the four jobs that the requirement names.
- S4, code: the cross-reference to the spec name stays in the comment above the job.
- S5, tests: a `FROM` line that names an earlier build stage is skipped. Digests are lowercase hex. "One docker entry" means exactly one. `default-days` is the number 7. The refusal cases rest on the summary line `lint-config: 1 problem(s)` of today's check.
- S5, code: a plugin with no `module` line is named `(no module)`. The new rule reads the plugin list with `awk`, which the script already uses.
- S6, tests: the scan step counts only as a script that is exactly `task workflows:scan`, with no `if`, no `continue-on-error` and no `DIR` in an `env`. Several `gomod` entries are allowed, and each needs the number 7. "The task passes" means exit 0 and the scanner's line `No findings to report`.
- S6, code: the new cooldown carries a short comment, as the other cooldowns do.

## Bugs, fix slices and leads

- Bugs fixed: none. Fix slices: none. Bugs left by a writer: none.
- Lead, flaky spec from before the change: "PersistentVolumeClaims of a ModulePackage: deletes claims with the package when spec.dataPolicy is Delete" (`test/integration/reconcile/claims_test.go`) failed once in 9 full runs of `task dev:test` by the build session, with a write conflict (409) on a claim. The helper `removeClaims` reads a claim and updates it without a retry. The cause is not proven. The change touches no Go file.
- Lead: `.github/scripts/lint-config-check.sh` printed "Taskfile.yml does not read .golangci-lint-version" once in 56 runs of an S1 writer, in a rule that this change does not touch. Not seen again in about 30 later runs.
- Lead: `Taskfile.yml` names `registry:2` by tag alone as the default of `REGISTRY_IMAGE` (the local registry). The change covers the `Dockerfile`, the workflow services and the devcontainer.
- Lead: the new plugin rule would read a nested `version` key inside a plugin item as the version of that plugin. The plugin items of the linter build file hold no nested key.
- Lead: `.tasks/workflows-scan-test.sh` now scans the repository four times (three older cases for one audit each, and the case for no finding).
- Points that no scenario covers, named by the test writers: "each exception with its reason in a comment"; the script "fetches only from its fetch remote"; "a branch" as a plugin version (the form rule refuses it, and the build session tried it); how the token, the user and the registry reach a login script (the scenario tests only that the script holds no expression); a login hidden behind a variable or a helper script.

## Disputed tests

None.

## Base failures and checkout failures

None. The one failed run of the test command (below) was not seen on the default branch, so it is no base failure.

## Failed checks

- S1, step (g), first run of `task dev:test`: exit 201, the flaky spec above. The focused spec passed 15 of 15 on a scratch worktree of `origin/main` and 15 of 15 on the branch; the whole package passed 4 of 4 on `origin/main`. The test binary had the same checksum on both trees. One fresh code writer (repeat round) changed nothing, and its run passed. The second run of the build session passed. Nothing was restored.
- S2, tests commit and code commit: the first titles were 73 and 72 characters. They were shortened before the commits.
- S4, code writer: one sentence of its docs edit was false ("A called job cannot declare an Environment"). The same writer corrected it before the commit.
- No red check, test lock or check command failed.

## Deviations of writers

- S1: the first code writer wrote two docs edits with a script, against its brief. The build session read the result, and it was correct.

## Not verified

- That GitHub accepts the push of a bot job with the token in the address, and that the token does not show in a log. One local path was tried: git 2.56.1 prints the address without the token when the push fails on a closed port.
- That the named permissions of each App token are enough on GitHub. For release-please the plan rests on the record of the library repository.
- That the dispatch starts a run, and that the run gets the key (see S4).
- That the docker parser of Dependabot reads the `FROM` line with `--platform=$BUILDPLATFORM`. The evidence file says "not read".
- The byte compare of the wiring check script with the org repository: the local run is offline, and CI compares it.
- The tool versions of the runner. Local: Task 3.52.0 (CI installs 3.54.0), zizmor 1.33.1 (checksum checked), yq v4.54.3, git 2.56.1.

## Stops

- This build is a resume. The earlier build session stopped before it closed a slice: the tree was clean, no stash was made, and this run started at S1, step (a). The plan gate record and the draft pull request existed. The run record got a new `started` event on the word of the resume, with no question to the owner. No earlier slice exists, so this report holds every assumption, bug and failed check of the build.
- No other stop. No question went to the owner.

## Standing answers of the owner

The owner gave four standing answers for the builds of this release on 2026-12-12. None was used during the build. They apply at verify:

- A branch commit whose scope the repo guide does not list is kept, with one record line per reported commit.
- A branch commit with no scope is kept, in the same way.
- When only text findings are left after the first fix round, one more fix round and one more verify pass run without a question.
- Text findings that are left after that are fixed in one commit, with no further verify pass, and the result goes to the owner's review.

## Rules and commands

Project rules: i2c.yaml repo.rules.commit, i2c.yaml repo.rules.release, AGENTS.md ## Text rules

Check command: `task check:commit`, exit 0 at each code commit (not run at a tests commit)

Test command: `task dev:test`, exit 0 at each code commit (S1 on the second run)

## Docs

Docs commit: `707ce1ed` docs(workflows): correct which jobs run the controller module scripts

The docs writer read the docs that the slices wrote (`AGENTS.md`, `references/testing-and-lint.md`, `references/release-cascade.md`, `references/release-units.md`) and the comments of the changed workflows against the tree, and found them true. It corrected two header comments, comment lines only: `hack/controller-module/bot-pr.sh` named a job `module-image-pr-publish` that does not exist, and `hack/controller-module/image.sh` named `release.yml` as a runner of the script. After the docs commit, `task dev:test` and `task check:commit` passed.

Open point of the docs pass: `references/release-cascade.md` holds the older parenthesis "(only deleting the org secret is pending)". The files of the repo do not show whether an organization secret of that name still exists. It needs a look at the secrets of the organization.

## Fix round

The verify pass of 2026-12-12 (a fresh sub-agent, on head `63ef3ae2`) made one finding and no other: 0 critical, 1 warning, 0 suggestions. The test command, the check command, the test lock, the docs check, the check for unasked work and the comparison with the specs gave no finding.

- Finding (past commit): the docs commit `707ce1ed` "docs(workflows): correct which jobs run the controller module scripts" changes two files under `hack/controller-module/`, comment lines only. The repo guide says: "Tooling under `hack/controller-module/` is `ci` or `build`, never `fix` or `feat`". The commit has the type `docs`. The type releases nothing, and only the title of the pull request reaches `main`.
- Route: past commit. No code can fix it, because the flow never amends a commit.
- Question to the owner, asked by the coordinator session in the Plannotator Inbox on 2026-12-12: "Is the `docs` commit kept, and does the result come to you now?"
- Answer of the owner: "Keep it, and send the result review now". The option said: the answer is recorded in the build report; no second verify pass; the review lists the finding.
- Outcome: the commit stays, and the finding is closed by the record below.

No second verify pass ran, by the owner's answer. No verify pass has read the commit that holds this section and its record. The round changed no code, no test and no doc; its only commit is the one that holds this section.

Questions put to the owner in this round: the one above. Leads of the verify pass: the digest of `registry:2` stands in three files and no test compares the copies; the lint config check reads the plugin list with `awk` and its test with `yq`; `ZIZMOR_SHA256` takes a value from the environment; the test-file patterns of `i2c.yaml` do not cover the shell test scripts, so the test lock does not see an edit of them (no code commit of this branch touched one); the scope `workflows` also covers the `Dockerfile`, the plugin file and the devcontainer in `e328d13f`; `CONSTITUTION.md` lists fewer commit types than `AGENTS.md`.

Project rules: i2c.yaml repo.rules.commit, i2c.yaml repo.rules.release, AGENTS.md ## Text rules

Check command: `task check:commit`, run before the commit of this section

### Answers

- Answer: past | 707ce1edf3a12394a77b87295a59a921c41eba64 | keep | type docs for files under hack/controller-module | 2026-12-12T18:45Z
