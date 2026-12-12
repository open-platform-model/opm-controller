# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### How is the module image job repaired, which gets no release App key when a release calls it?

> The release run starts module-image.yml by dispatch, and module-image.yml can no longer be called

**Doubt:** No run before the next controller release shows that a dispatch from the release run starts the module image workflow and that its publish job then gets the key.

### Does the release run wait for the module image run that it started?

> No: it starts the run and ends

**Doubt:** A failed module image run no longer turns the release run red, and GitHub may notify nobody of it, so a controller module that stays behind can go unseen.

### With which token does the release run start the module image workflow?

> The workflow token of a job whose only grant is actions: write

**Doubt:** The grant on Actions lets that job start any workflow of the repo that accepts a dispatch and cancel any run; only the fixed command of its one step keeps it to the module image workflow.

### How do the two bot jobs push, once their checkout stores no credential?

> bot-pr.sh gets a push target of its own, and the step passes an address that carries the App token

**Doubt:** The token stands in the argument of git push, as in the job that advances the module identity, and the fetch of main goes with no credential, which works only while the repository is public.

### Which permissions does each release App token name?

> What its job uses: contents and pull requests for release-please and the two bot jobs, contents only for the job that advances the module identity

**Doubt:** release-please may call an endpoint that needs the issues permission in a case that no release of the library has met; the first controller release after the merge shows it.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| Which findings of the workflow scanner are fixed before 1.0.0? | Every scanner finding, in one change for each repo | owner |
| How is the docs-kit publish workflow pinned? | It stays pinned by release tag, and the scanner exception is recorded | owner |
| Do the hardening changes add a workflow scanner to CI? | Fixes, and the scanner as a check on every pull request | owner |
| What happens to each of the 29 findings that the scanner reports in opm-controller? | Fix 24 and except 5: fix the 16 checkouts, the 4 App tokens, the 2 login steps, the Go module cooldown and the local module image call; except the 4 docs-kit calls by tag and the trigger of the cascade gates, each with its reason | agent |
| How strict is the scan that gates a pull request? | The default level, offline, and any finding fails | agent |
| What happens to the items of the hardening list that the scanner does not see? | They are fixed in this change, each held by a test: the images by digest, the linter plugin at an exact version, the docker entry of Dependabot, and the Go image of the devcontainer | agent |
| How is the module image job repaired, which gets no release App key when a release calls it? | The release run starts module-image.yml by dispatch, and module-image.yml can no longer be called | agent |
| Does the release run wait for the module image run that it started? | No: it starts the run and ends | agent |
| Does this change touch the Task version that the workflows install? | No: every workflow of opm-controller installs the exact version 3.54.0 | agent |
| Does this change remove the privileged flag of the devcontainer? | No: it stays, and the proposal names it as out of scope | agent |

### Which findings of the workflow scanner are fixed before 1.0.0?

> Every scanner finding, in one change for each repo

**Why:** The owner, on 2026-12-11, in the thread of the road to 1.0.0: "I would also do the hardening pass."

**Not chosen:**

- Only the findings on the release path: Known findings ship in 1.0.0

---

### How is the docs-kit publish workflow pinned?

> It stays pinned by release tag, and the scanner exception is recorded

**Why:** The owner, on 2026-12-11: "I believe we have immutable tags configured in github, which should garantuee this"

**Not chosen:**

- It moves to a commit SHA like every other action: The site would no longer trust the signed bundle

---

### Do the hardening changes add a workflow scanner to CI?

> Fixes, and the scanner as a check on every pull request

**Why:** recommendation: A fix that no check holds comes back, and the exception for the docs workflow pin needs a place that a tool reads.

**Not chosen:**

- Fixes only: Nothing stops a finding from coming back

---

### What happens to each of the 29 findings that the scanner reports in opm-controller?

> Fix 24 and except 5: fix the 16 checkouts, the 4 App tokens, the 2 login steps, the Go module cooldown and the local module image call; except the 4 docs-kit calls by tag and the trigger of the cascade gates, each with its reason

**Why:** The owner decided that every finding is fixed. The docs-kit pin is the exception of the owner, and two specs of this repo ask for the tag pin and for the trigger of the cascade gates.

**Not chosen:**

- The same, but except the checkouts of the jobs that never push: A stored token stays readable by every later step of those jobs, and the exception list grows by eleven lines that each need a reason

---

### How strict is the scan that gates a pull request?

> The default level, offline, and any finding fails

**Why:** The default level is the one that the organization shares, and it reports every item of the list that a scanner can see.

**Not chosen:**

- The pedantic level: It adds 23 findings, of which 21 are on permission comments, concurrency groups and expressions of low risk, and the repo would leave the level that the other repos of the hardening pass use

---

### What happens to the items of the hardening list that the scanner does not see?

> They are fixed in this change, each held by a test: the images by digest, the linter plugin at an exact version, the docker entry of Dependabot, and the Go image of the devcontainer

**Why:** The list is the scope of the change, and a fix that no check holds comes back.

**Not chosen:**

- They wait for a later change: The owner decided that the hardening pass lands before 1.0.0 in one change for each repo

---

### How is the module image job repaired, which gets no release App key when a release calls it?

> The release run starts module-image.yml by dispatch, and module-image.yml can no longer be called

**Why:** A dispatch is the path that passed twice in this repo. One definition of the job stays, and only a job in the Environment names the key.

**Not chosen:**

- The call stays, and the calling job passes the key by name, as the GitHub docs describe: The wiring check of this repo refuses it: the calling job names the key and cannot declare the Environment, and the check script is a copy that this repo cannot change
- A copy of the publish job stands inside release.yml: Two copies of a job that reads the release key drift

---

### Does the release run wait for the module image run that it started?

> No: it starts the run and ends

**Why:** A wait rests on behaviour that no test of the repo can show. The release is published before this job, and the dispatch by hand stays as the recovery.

**Not chosen:**

- Yes: it waits and fails when the module image run fails: The job would need the id of the started run, which the dispatch call of the runner may not return, and it would hold a job with a write grant open for up to 25 minutes

---

### Does this change touch the Task version that the workflows install?

> No: every workflow of opm-controller installs the exact version 3.54.0

**Why:** The ten install steps name the exact version already.

---

### Does this change remove the privileged flag of the devcontainer?

> No: it stays, and the proposal names it as out of scope

**Why:** The plan of the road to 1.0.0 places this item after the stable release.

**Not chosen:**

- Yes: The road to 1.0.0 places it after the stable release, and the docker feature of the devcontainer would need another design

---

### Critical behaviours

| Behaviour | Criterion | Why | Marked by |
| --- | --- | --- | --- |
| The workflow scanner runs in the required job of every pull request and a finding fails it | security | It decides whether a workflow that can hold a write token or a secret merges with a known unsafe form. | agent |
| Every scanner exception stands in one config file with its reason | security | An exception that is wider than written lets an unpinned action or an unsafe trigger run with the rights of a publishing job. | agent |
| A reusable-workflow call does not pass the release App key | security | It decides which run and which job can read the release App key. | agent |
| A controller release opens one pull request on module/controller-image | security | The job that starts the module image run holds a write grant on Actions, and the run that it starts reads the release App key. | agent |
| A checkout stores no credential, and a bot job pushes with a token that its step names | security | It decides where the release App token and the workflow token stand while later steps of a job run. | agent |
| A release App token names the permissions it uses | security | It decides what a leaked release App token can write. | agent |
| A registry login passes its token and its user through the environment | security | An expression in script text becomes code of a step that holds a token with the right to push packages. | agent |
| An image of a workflow service or of the Dockerfile is named by tag and digest | security | The image decides which code runs inside a release job and which base the released controller image is built on. | agent |

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Which scanner runs? | zizmor 1.33.1, the scanner and the version that the hardening pass uses in every repo | agent |
| How does CI get the scanner? | The release archive of the exact version, checked against a sha256 that this repo commits, before anything from it runs | rule |
| Where in CI does the scan run? | As steps of the required Lint job, after the wiring check and the docs-kit pin check | agent |
| Where do the scan tasks and the pin of the scanner live? | In a new task file, .tasks/workflows.yaml, with the version and the sha256 as its variables | agent |
| Where are the scanner exceptions written? | Only in the config file .github/zizmor.yml, each with its reason in a comment | agent |
| How is the docs-kit tag pin excepted? | A pin policy for the docs-kit repository only: a ref is enough there, and every other action needs a full commit SHA | agent |
| How is the trigger of the cascade gates excepted? | An ignore of the trigger audit for that one file, in the config | agent |
| With which token does the release run start the module image workflow? | The workflow token of a job whose only grant is actions: write | agent |
| What does the job hold that starts the module image run? | One run step with a fixed command, the tag through the environment, no checkout and no action | agent |
| How do the two bot jobs push, once their checkout stores no credential? | bot-pr.sh gets a push target of its own, and the step passes an address that carries the App token | agent |
| Which permissions does each release App token name? | What its job uses: contents and pull requests for release-please and the two bot jobs, contents only for the job that advances the module identity | agent |
| What holds an image to a digest, when the scan at its default level does not report a tag? | A test of the files: each service image of a workflow and each FROM line of the Dockerfile holds a tag and a sha256 digest | agent |
| Test seam of the workflow scan: where do its tests go? | Through the scan task: on small fixture trees, one for each rule and each exception, and on the tree of the repository | agent |
| Test seam of the scanner install: where do its tests go? | Through the install task, with a stand-in for the download that hands over a prepared archive | agent |
| Test seam of the workflow and config files: where do their tests go? | Through the files, read as YAML and as text by the scanner test script | agent |
| Test seam of the bot pull request script: where do its tests go? | Through the script, in its existing offline test: a scratch origin and a stand-in for gh | agent |
| Test seam of the lint config check: where do its tests go? | Through the check script, in its existing scenario test: a copy of the tree for each defect | agent |
| Test seam of what GitHub runs: where do its tests go? | Not proven by a test | agent |

### Which scanner runs?

> zizmor 1.33.1, the scanner and the version that the hardening pass uses in every repo

**Why:** One scanner at one version gives one list of rules for the organization. Its library sheet holds no flag.

**Not chosen:**

- Another scanner for this repo: The repos would report different findings for the same workflow form

---

### How does CI get the scanner?

> The release archive of the exact version, checked against a sha256 that this repo commits, before anything from it runs

**Why:** The requirement on tools installed at an exact version asks for a sha256 kept in this repo for every tool that a run step downloads, and forbids a script piped into a shell. So the official action, a pip install and a container image are out.

---

### Where in CI does the scan run?

> As steps of the required Lint job, after the wiring check and the docs-kit pin check

**Why:** The Lint job is one of the two required checks, and it already holds the offline checks of the workflow files. The wiring config allows only pinned actions before the wiring step, so the scanner steps stand after it.

**Not chosen:**

- As a job of its own in the same workflow: The job is not required until the owner adds it to the ruleset of main, and it repeats the checkout and the install of Task

---

### Where do the scan tasks and the pin of the scanner live?

> In a new task file, .tasks/workflows.yaml, with the version and the sha256 as its variables

**Why:** The task names stay the same as in the other repos; only the file that holds them follows the layout of this repo.

**Not chosen:**

- In Taskfile.yml, as in the library repository: The guide of this repo asks for new automation as a task file under .tasks, and this repo keeps the version and the sha256 of a tool in the task file of that tool

---

### Where are the scanner exceptions written?

> Only in the config file .github/zizmor.yml, each with its reason in a comment

**Why:** One file shows what the repo accepts and why, and a test can hold it to exactly two exceptions.

**Not chosen:**

- As ignore comments in the workflow files: The exceptions would be spread over the workflows, with no one place to review

---

### How is the docs-kit tag pin excepted?

> A pin policy for the docs-kit repository only: a ref is enough there, and every other action needs a full commit SHA

**Why:** The policy names what is accepted, not where, and it leaves the rule strict for every other action.

**Not chosen:**

- An ignore of the pin audit for the four lines: An ignore by line breaks when a line moves, and an ignore by file would accept any unpinned action in release.yml

---

### How is the trigger of the cascade gates excepted?

> An ignore of the trigger audit for that one file, in the config

**Why:** The spec asks for this trigger in this one file, and the wiring check holds the file to a fixed shape.

**Not chosen:**

- An ignore of the trigger audit for every file: A new workflow on pull_request_target would pass unseen

---

### With which token does the release run start the module image workflow?

> The workflow token of a job whose only grant is actions: write

**Why:** GitHub starts a run for a dispatch that the workflow token sends. The job then needs no secret at all.

**Not chosen:**

- The release App token: One more job would read the release key, and the App holds no permission on Actions, so the owner would have to widen the App

---

### What does the job hold that starts the module image run?

> One run step with a fixed command, the tag through the environment, no checkout and no action

**Why:** A job with a write grant should run nothing that a pull request can change without a review of the workflow file itself.

**Not chosen:**

- A checkout and a script of the repo: Code of the repo would run in a job with a write grant

---

### How do the two bot jobs push, once their checkout stores no credential?

> bot-pr.sh gets a push target of its own, and the step passes an address that carries the App token

**Why:** The job that advances the module identity already pushes this way. The token then lives only in the environment of one step.

**Not chosen:**

- The step writes the token into the git config before the script runs: The token would stand in .git/config again, the file that the script guards against a leak
- The two checkouts keep the stored token, with a scanner exception: The exception would stand on the two jobs that hold the release App token

---

### Which permissions does each release App token name?

> What its job uses: contents and pull requests for release-please and the two bot jobs, contents only for the job that advances the module identity

**Why:** The library runs release-please with contents and pull requests only. The identity job makes one push. The bot jobs push once and call the pull request API.

**Not chosen:**

- Everything that the App holds, in each step: Naming every permission changes nothing: the token would still hold the issues permission that no job uses

---

### What holds an image to a digest, when the scan at its default level does not report a tag?

> A test of the files: each service image of a workflow and each FROM line of the Dockerfile holds a tag and a sha256 digest

**Why:** A test of the files covers the workflows and the Dockerfile with one rule.

**Not chosen:**

- The pedantic level of the scanner: It adds 21 other findings, and it does not read the Dockerfile

---

### Test seam of the workflow scan: where do its tests go?

> Through the scan task: on small fixture trees, one for each rule and each exception, and on the tree of the repository

**Why:** The task is what CI and a person call. A fixture tree shows that a rule still refuses and an exception still holds, also after a version bump of the scanner.

---

### Test seam of the scanner install: where do its tests go?

> Through the install task, with a stand-in for the download that hands over a prepared archive

**Why:** The order of download, check and extract is what the rule of the repo asks for, and a stand-in for curl shows it with no network.

---

### Test seam of the workflow and config files: where do their tests go?

> Through the files, read as YAML and as text by the scanner test script

**Why:** GitHub, Dependabot and docker read these files. A test that reads the same keys holds what the scanner cannot see: the steps of the Lint job, the job that starts the module image run, the inputs of the App token steps, the images, the Dependabot entries and the devcontainer.

---

### Test seam of the bot pull request script: where do its tests go?

> Through the script, in its existing offline test: a scratch origin and a stand-in for gh

**Why:** The test already runs the script against a real git repository on disk. A fetch remote that cannot be pushed to shows that the push goes to the push target.

---

### Test seam of the lint config check: where do its tests go?

> Through the check script, in its existing scenario test: a copy of the tree for each defect

**Why:** The scenario test of the check already runs one copy of the tree for each refusal, in the Lint job.

---

### Test seam of what GitHub runs: where do its tests go?

> Not proven by a test

**Why:** No test of the repo can start a workflow. The files that GitHub reads are tested in their own row. The pull request of this change shows the Lint job in a real run, and the next controller release shows the dispatch, the App token permissions and the push of a bot job.

**Not chosen:**

- A throwaway repository on GitHub with an App of its own that runs the workflows: It needs a second repository, a second App and its key for behaviour that the GitHub docs describe and that this repo has shown by hand twice

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| What does a caller of the scan use? | One task, workflows:scan, with an optional tree to scan; it passes when the scan reports no finding | agent |
| How does a caller tell a finding from a scanner that is missing? | The task fails before it scans when the scanner on PATH is not the pinned version, with a message that names the install task; a finding prints its audit and its file | agent |
| What are the tasks and the files called? | As in the library repository: the tasks workflows:scan, workflows:scan:install and workflows:scan:test, the config .github/zizmor.yml, the test script .tasks/workflows-scan-test.sh and its fixture trees under .tasks/workflows-scan/testdata | agent |
| What is the push target of bot-pr.sh, and who builds it? | The variable PUSH_REMOTE, by default the fetch remote; the workflow step builds the address from the token and the repository that it already holds | agent |
| Which specs hold the rules? | The specs that hold these rules today: workflow-hardening for the scanner and the workflow rules, controller-module-release for the start of the module image run, lint-config-check for the plugin version | agent |
| How are the two requirements on the release App key changed? | Both keep their names and the names of their scenarios; their text is corrected, and one scenario is added | agent |
| Which local check runs the scan? | None of the commit checks: the required Lint job runs it, and the guide of the repo names the scan tasks beside the wiring check for an edit under .github | agent |
| How is a pinned image written? | Tag and digest together, with the digest of the multi-platform index | agent |
| What does the docker entry of Dependabot hold? | The root folder, a weekly run, a cooldown of seven days and the commit prefix build | agent |
| How is the linter plugin pinned? | At v0.11.0, the version that latest means today, and the lint config check refuses a plugin version that is not exact | agent |
| How does the devcontainer follow the Go version? | Its image names the Go version of the go line of go.mod, and a test holds the two together | agent |

### What does a caller of the scan use?

> One task, workflows:scan, with an optional tree to scan; it passes when the scan reports no finding

**Why:** CI, a person and the tests call the same task, so the command line of the scanner stands in one place.

---

### How does a caller tell a finding from a scanner that is missing?

> The task fails before it scans when the scanner on PATH is not the pinned version, with a message that names the install task; a finding prints its audit and its file

**Why:** A scan with another version can report other findings, so it must not run.

**Not chosen:**

- The task installs the scanner itself when it is missing: A scan would then need the network, and a check would download a binary as a side effect

---

### What are the tasks and the files called?

> As in the library repository: the tasks workflows:scan, workflows:scan:install and workflows:scan:test, the config .github/zizmor.yml, the test script .tasks/workflows-scan-test.sh and its fixture trees under .tasks/workflows-scan/testdata

**Why:** The hardening pass uses one form in every repo.

**Not chosen:**

- Names of this repo only: A person who knows the form in one repo would have to learn it again here

---

### What is the push target of bot-pr.sh, and who builds it?

> The variable PUSH_REMOTE, by default the fetch remote; the workflow step builds the address from the token and the repository that it already holds

**Why:** With a default, every caller of today works unchanged, and the test passes a folder as the target.

**Not chosen:**

- The script builds the address itself from the token: The offline test could not push to a folder, and the script would decide the host

---

### Which specs hold the rules?

> The specs that hold these rules today: workflow-hardening for the scanner and the workflow rules, controller-module-release for the start of the module image run, lint-config-check for the plugin version

**Why:** Each rule goes beside the rules that it extends or corrects.

**Not chosen:**

- A new capability for the scanner: The rules on the same workflow files would stand in two specs

---

### How are the two requirements on the release App key changed?

> Both keep their names and the names of their scenarios; their text is corrected, and one scenario is added

**Why:** Only the reading of GitHub in the text was wrong, not the rule.

**Not chosen:**

- The requirement on the reusable call is removed and a new one is added: The rule that no call passes the key stays true and the wiring check enforces it; a removed requirement would say that it went away

---

### Which local check runs the scan?

> None of the commit checks: the required Lint job runs it, and the guide of the repo names the scan tasks beside the wiring check for an edit under .github

**Why:** This repo has no check task before a push, and the wiring check of the same files is not in the commit check either.

**Not chosen:**

- The commit check, check:commit: Every commit, also one of Go code only, would need the scanner at the pinned version on PATH

---

### How is a pinned image written?

> Tag and digest together, with the digest of the multi-platform index

**Why:** The tag says what the digest is, and the digest decides what runs.

**Not chosen:**

- The digest alone: A reader and Dependabot could no longer tell which version the digest is

---

### What does the docker entry of Dependabot hold?

> The root folder, a weekly run, a cooldown of seven days and the commit prefix build

**Why:** The Go module entry uses build, and a new base image ships with the next release of a real change.

**Not chosen:**

- The same with the commit prefix fix: Each move of a base image would cut a controller release by itself

---

### How is the linter plugin pinned?

> At v0.11.0, the version that latest means today, and the lint config check refuses a plugin version that is not exact

**Why:** The check already holds the linter version of the same file, and its scenario test runs in the Lint job.

**Not chosen:**

- At v0.11.0, with no check: Nothing would stop latest from coming back

---

### How does the devcontainer follow the Go version?

> Its image names the Go version of the go line of go.mod, and a test holds the two together

**Why:** The image was two minor versions behind because nothing compared it.

**Not chosen:**

- One edit of the image, with no test: The two disagree again after the next move of the Go version

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut into slices? | Six slices: the scanner with its config and tests; the checkouts and the push of the bot jobs; the permissions of the App tokens; the start of the module image run; the fixes that the scan does not see; the last scanner fixes with the scan of the repository turned on | agent |

### How is the change cut into slices?

> Six slices: the scanner with its config and tests; the checkouts and the push of the bot jobs; the permissions of the App tokens; the start of the module image run; the fixes that the scan does not see; the last scanner fixes with the scan of the repository turned on

**Why:** The first slice is green while the repository still has findings. Each later slice starts from a scan that is red for its own findings, and each critical behaviour gets a review of its own.

**Not chosen:**

- Two slices as in the library repository: the scanner, then every fix: One slice would hold six critical behaviours in a dozen files, too much for one review
