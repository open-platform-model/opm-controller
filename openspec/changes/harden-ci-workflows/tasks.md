# Tasks

## 1. The scan task, its config and its tests

- [x] 1.1 Add the tests: `.tasks/workflows-scan-test.sh` and its fixture trees under `.tasks/workflows-scan/testdata/`. They cover the scenarios "An action pinned by a tag is refused", "A dangerous trigger is refused", "A Dependabot entry with no cooldown is refused", "A checkout that stores its credential is refused", "An App token with no named permission is refused", "An expression in script text is refused", "The docs-kit workflow at a release tag is accepted", "The cascade gates trigger is accepted", "The config holds no other exception", "No workflow carries an ignore comment", "The downloaded archive matches the pin", "The downloaded archive does not match the pin", "The scanner on PATH is another version" and "The required job installs the scanner and runs the scanner tests". Verify: the script runs each case and prints one line for it.
- [x] 1.2 `.tasks/workflows.yaml`: add the task file with the pin `ZIZMOR_VERSION` and `ZIZMOR_SHA256` and the tasks `scan:install`, `scan` and `scan:test`, as the design gives them, and include it in `Taskfile.yml` under the name `workflows`. Verify: `task workflows:scan:install DIR=<folder>` leaves `<folder>/zizmor`, and `<folder>/zizmor --version` prints the pinned version.
- [x] 1.3 `.github/zizmor.yml`: add the config with the two exceptions, each with its reason in a comment. Verify: the cases of the two exceptions and of the config content pass.
- [x] 1.4 `.github/workflows/lint.yml`: after the step "docs-kit pins agree", add the step that installs the scanner and puts its folder on the path, and the step that runs `task workflows:scan:test`. Verify: `task cascade:wiring:check` passes.
- [x] 1.5 Docs: add the section on the workflow scan to `references/testing-and-lint.md`, and the three tasks to the commands table of `AGENTS.md`.
- [x] 1.6 Gates: `task workflows:scan:test`, `task cascade:wiring:check` and `task dev:fmt dev:vet dev:lint dev:test` pass.

## 2. No checkout stores a credential, and the bot jobs push through a push target

- [x] 2.1 Extend the tests. `hack/controller-module/test-bot-pr.sh` covers the scenarios "A new branch goes to the push target", "A bot-only branch is rebuilt through the push target", "No push target is set" and "The push target refuses the push". `.tasks/workflows-scan-test.sh` covers "No checkout stores its credential" and "A bot job checks out without the App token". Verify: each script runs each new case and prints one line for it.
- [x] 2.2 `hack/controller-module/bot-pr.sh`: read `PUSH_REMOTE`, with the fetch remote as its default, and push to it in the three push lines. Bring the header comment and the comment on the stored push token in line. Verify: the cases of the push target pass, and the eight cases of today pass unchanged.
- [x] 2.3 Every workflow: give each checkout step that lacks it the input `persist-credentials: false` (sixteen steps in ten files). Bring the comment of `lint.yml` on the checkout credentials of the `Lint` job in line. Verify: the case "No checkout stores its credential" passes.
- [x] 2.4 `module-image.yml` and `module-deps.yml`, job `publish`: remove the `token` input of the checkout, and give the step that runs `bot-pr.sh` the variable `PUSH_REMOTE`, as the design gives it. Verify: the case "A bot job checks out without the App token" passes, and `task cascade:wiring:check` passes.
- [x] 2.5 Gates: `task controller-module:bot-pr:test`, `task workflows:scan:test`, `task cascade:wiring:check` and `task dev:fmt dev:vet dev:lint dev:test` pass, and `task workflows:scan` reports no `artipacked` finding.

## 3. Each release App token names its permissions

- [x] 3.1 Extend the tests in `.tasks/workflows-scan-test.sh`. They cover the scenarios "Each App token names exactly its permissions" and "No App token reaches another repository". Verify: the script runs each new case and prints one line for it.
- [x] 3.2 `release.yml`, `module-image.yml` and `module-deps.yml`: give the four App token steps their `permission-` inputs, as the design gives them. Verify: the two cases pass, and `task cascade:wiring:check` passes.
- [x] 3.3 Docs: `references/release-cascade.md` says which permissions each release App token holds.
- [x] 3.4 Gates: `task workflows:scan:test`, `task cascade:wiring:check` and `task dev:fmt dev:vet dev:lint dev:test` pass, and `task workflows:scan` reports no `github-app` finding.

## 4. A controller release starts the module image run by dispatch

- [x] 4.1 Extend the tests in `.tasks/workflows-scan-test.sh`. They cover the scenarios "Module image PR call passes no key", "The module image workflow cannot be called", "Key not yet moved", "Image PR created with the release App's token" and "The release run starts the module image workflow". The scenario "Every key reader runs in the release Environment" stays covered by `task cascade:wiring:check`. Verify: the script runs each new case and prints one line for it.
- [x] 4.2 `.github/workflows/module-image.yml`: remove the `workflow_call` trigger, and bring the header comment in line. Verify: the case "The module image workflow cannot be called" passes.
- [x] 4.3 `.github/workflows/release.yml`: replace the call of the `module-image-pr` job with the one step that starts the run, as the design gives it, and bring the comment above the job in line. Verify: the cases of the job pass, and `task cascade:wiring:check` passes.
- [x] 4.4 Docs: `references/release-units.md` and `references/release-cascade.md` say that a release starts the module image run, that the release run does not wait for it, where a failed run shows, and that no called job reads the release App key.
- [x] 4.5 Gates: `task workflows:scan:test`, `task cascade:wiring:check` and `task dev:fmt dev:vet dev:lint dev:test` pass, and `task workflows:scan` reports no `self-repository` finding.

## 5. The fixes that the scan does not see

- [x] 5.1 Extend the tests. `.tasks/workflows-scan-test.sh` covers the scenarios "A workflow service image holds a digest", "A Dockerfile image holds a digest", "The docker entry keeps the Dockerfile images up to date" and "The devcontainer follows go.mod". `.github/scripts/lint-config-check-test.sh` covers "A plugin at latest", "A plugin with no version" and "The plugin of the tree is exact". Verify: each script runs each new case and prints one line for it.
- [x] 5.2 `.github/scripts/lint-config-check.sh`: refuse a plugin of `.custom-gcl.yml` whose version is not of the form `vX.Y.Z`, with one line that names its module, and bring the header comment in line. Verify: the two refusal cases pass.
- [x] 5.3 `.custom-gcl.yml`: name `v0.11.0` for the plugin `sigs.k8s.io/logtools`. Verify: `task dev:lint:config` and `task dev:lint` pass.
- [x] 5.4 `Dockerfile`, `.github/workflows/test.yml` and `.github/workflows/release.yml`: read the index digest of each of the three tags from its registry, and write each image as tag and digest. Verify: the two image cases pass, and `task docker:build` builds the image.
- [x] 5.5 `.github/dependabot.yml`: add the `docker` entry, as the design gives it. Verify: the case of the docker entry passes.
- [x] 5.6 `.devcontainer/devcontainer.json`: name the Go version of `go.mod` in the image. Verify: the case of the devcontainer passes.
- [x] 5.7 Docs: `references/testing-and-lint.md` says how the plugin version and the digest of an image move.
- [x] 5.8 Gates: `task workflows:scan:test`, `task dev:lint:config:test`, `task cascade:wiring:check` and `task dev:fmt dev:vet dev:lint dev:test` pass.

## 6. The repository passes the scan, and CI holds it there

- [ ] 6.1 Extend the tests in `.tasks/workflows-scan-test.sh`. They cover the scenarios "No login script holds an expression", "The Go module entry has a cooldown", "The repository has no finding" and "The required job scans the repository". Verify: the script runs each new case and prints one line for it.
- [ ] 6.2 `release.yml` and `publish-fixtures.yml`: pass the token, the user and the registry of the two `docker login` steps through the environment, as the design gives it. Verify: the case of the login scripts passes, and `task cascade:wiring:check` passes.
- [ ] 6.3 `.github/dependabot.yml`: give the `gomod` entry a cooldown of 7 days. Verify: the case of the Go module entry passes.
- [ ] 6.4 `.github/workflows/lint.yml`: after the step that runs `task workflows:scan:test`, add the step that runs `task workflows:scan`. Verify: `task cascade:wiring:check` passes.
- [ ] 6.5 Docs: `references/testing-and-lint.md` and `AGENTS.md` say that the `Lint` job scans the repository and what to run after an edit under `.github/`.
- [ ] 6.6 Gates: `task workflows:scan`, `task workflows:scan:test`, `task cascade:wiring:check` and `task dev:fmt dev:vet dev:lint dev:test` pass.
