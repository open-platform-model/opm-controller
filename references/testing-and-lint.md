# Tests, lint and the linter version

Covers the three test tiers, how to run one test, what the lint config enforces, and how to move the golangci-lint version. Fixtures and registries are not covered here.

## Contents

- Test tiers
- Run one test
- Lint expectations
- The workflow scan
- Moving the golangci-lint version
- Moving the digest of an image
- Pitfalls
- Check before you finish

## Test tiers

Pick the lightest tier that proves the behaviour.

| Tier | Where | What it proves | Runs in |
| --- | --- | --- | --- |
| Unit | `internal/*/` | Single-package logic | `task dev:test` |
| Integration | `test/integration/` (`apply`, `crdvalidation`, `controllermodule`, `reconcile`) | Cross-package behaviour against a real API server (envtest) | `task dev:test` |
| E2E | `test/e2e/` (`e2e` build tag) | The deployed controller on a Kind cluster | `task dev:e2e` |

- `task dev:test` runs unit and integration tests and excludes `/test/e2e`. No Kind test runs in the default path.
- `task dev:test` runs `test/integration/reconcile` with the Ginkgo CLI of `go.mod` in four processes, each with an API server of its own, because its specs mostly wait. A plain `go test` of that suite needs `-timeout 45m`. A spec there shares nothing with another process, and names nothing outside its API server that another one could use.
- E2E needs Kind. It may install cert-manager unless `CERT_MANAGER_INSTALL_SKIP=true`. Say so in your report when you skipped e2e for lack of Kind or a cluster.
- Style: the suites use Ginkgo v2 and Gomega. A test that needs no cluster and no async assertion may use the standard `testing` package. In a suite, give `Describe`, `Context` and `It` descriptive text so `-ginkgo.focus` works. Use `Eventually` for async Kubernetes behaviour, never sleeps. Assert errors with `Expect(err).NotTo(HaveOccurred())` or `Expect(...).To(Succeed())`. Put repeated assertions in package-local helpers.
- `test/integration/controllermodule` renders the controller module (`modules/opm_controller`) against a platform generated from its own catalog pin. It needs core and the catalog from `CUE_REGISTRY` (GHCR under `task dev:test`), the `cue` CLI, mikefarah `yq` v4 and the kustomize binary that `task dev:test` passes as `KUSTOMIZE`. Without them its specs skip; under `OPM_TEST_REGISTRY_FORCE=1` (PR CI) they fail. Its minimum-controller-version spec needs none of them.
- The skew specs and the generation-defect spec need a catalog build older than the fixtures' build, which is `4.9.0` (`references/fixtures.md`). While the fixtures' catalog is `4.9.0` they skip with the reason that no older build exists, also under `OPM_TEST_REGISTRY_FORCE=1`: a plain skip, not a failure.
- `task -x deps:cascade:test` runs offline cases in the `Lint` job. Its full set (`CASCADE_TEST_SET=all`) adds the case that reads the pinned `.github` commit from the workflows and compares the checksums recorded there with this repo's cascade files. It needs `curl` and network access, and no GitHub token (`references/release-cascade.md`).
- `test/integration/crdvalidation` proves that every sample in `config/samples` is admitted by the CRDs.
- A test in `api/v1alpha1` runs in `task dev:test` and needs no cluster. It fails, with the file and the line, on an enhancement citation in the generated CRDs (`config/crd/bases`, the generated CUE data of `modules/opm_controller` and `dist/install.yaml`), in a Go comment of the API package, in any file of `config/samples` and in a string of the Go files under `cmd/`. After you change an API comment, generate the CRDs again so that the generated forms follow.

## Run one test

`task dev:test:one` runs one package or suite entrypoint (vars `TEST_PKG`, `RUN`, `FOCUS`) with the envtest assets set. The raw `go test` forms follow, for e2e and for hand runs. The envtest binaries are installed as a dependency of `task dev:test`: run it once to provision them. The Kubernetes version is derived from `k8s.io/api` in `go.mod` by `ENVTEST_K8S_VERSION` in `Taskfile.yml`. A value on the command line takes its place (`task dev:test ENVTEST_K8S_VERSION=<x.y.z>`).

CI runs the envtest tiers, the e2e suite and the install manifest twice: on the Kubernetes of `k8s.io/api` with the default node image of kind, and on `KUBERNETES_NEXT_VERSION` of `Taskfile.yml` (`task kubernetes:next-version` prints it). For the second run on Kind, `task kind:node-image KIND_NODE_IMAGE=<name>` builds the node image, and the same variable makes `task kind:setup` use it.

```bash
export KUBEBUILDER_ASSETS="$(./bin/setup-envtest use <k8s-minor> --bin-dir "$PWD/bin" -p path)"
go test ./internal/controller                                   # one package
go test -tags=e2e ./test/e2e -v -ginkgo.v                       # e2e only
KIND_CLUSTER=opm-controller-test-e2e go test -tags=e2e ./test/e2e -run <suite-func> -ginkgo.focus="should run successfully" -v -ginkgo.v
```

`<k8s-minor>` is the `1.N` that `task dev:test` prints in its envtest line. `KUBEBUILDER_ASSETS` must be an absolute path.

## Lint expectations

- `.golangci.yml` enables, among others: `errcheck`, `ginkgolinter`, `gocyclo`, `govet`, `misspell`, `modernize`, `revive`, `staticcheck`, `unused`, `depguard`, `logcheck`. Formatters: `gofmt` and `goimports`.
- `logcheck` (a custom plugin built from the custom-gcl config) validates structured logging and balanced key/value parameters.
- `lll` and `dupl` are relaxed in `api/*` and `internal/*`. Do not rely on the exclusions without need.
- The `depguard` rule keeps the controller from copying the library's Kubernetes tier decisions (the comment in `.golangci.yml` says why).
- `ginkgolinter` flags non-idiomatic Ginkgo.

## The workflow scan

`task workflows:scan` runs zizmor over `.github/workflows/` and `.github/dependabot.yml` under `.github/zizmor.yml`, offline. The pin is `ZIZMOR_VERSION` and `ZIZMOR_SHA256` in `.tasks/workflows.yaml`. The task fails before it scans when the zizmor on `PATH` is another version. The required `Lint` job runs it on every pull request and every push to `main` or `v1`, so a finding blocks the merge. After an edit under `.github/`, run `task workflows:scan`; after an edit of the scanner config or of the scan test, run `task workflows:scan:test` too.

- `task workflows:scan:install DIR=<folder>` downloads the pinned linux amd64 release into `<folder>` and checks its sha256 before it extracts anything. Put `<folder>` on `PATH`. The Lint job does the same with `$RUNNER_TEMP/zizmor`.
- `task workflows:scan:test` runs `.tasks/workflows-scan-test.sh`: one case for each rule, the two config exceptions, the install and the scanner steps of the Lint job. It needs the pinned zizmor on `PATH` and the `yq` of the runner. The cases scan the fixture trees under `.tasks/workflows-scan/testdata/`.
- `.github/zizmor.yml` holds the only two exceptions, each with its reason in a comment. A new exception needs a delta of the requirement on scanner exceptions. Never put an ignore comment in a workflow.
- Moving the pin: change the version and the sha256 of the archive of that release together, then run `task workflows:scan:test`.

## Moving the golangci-lint version

`.golangci-lint-version` is the only place that names the linter version. `Taskfile.yml` and `Makefile` read it. The custom-gcl config at the repo root repeats it because `golangci-lint custom` reads only that file; `task dev:lint:config` refuses a tree where the two differ.

The linter embeds the JSON schema of its own version, so `golangci-lint config verify` makes no request and the repository holds no schema file and no checksum file. The check runs it with the proxy variables at a closed local port. The binary that runs is the plugin build, which `golangci-lint custom` clones from the git tag of the version.

- **Any move** (patch, minor or major): edit `.golangci-lint-version` and the `version:` line of the custom-gcl config. Then run the commands below and read the new findings.
- `task dev:lint:config dev:lint:config:test dev:lint` must pass.
- A new linter version can report on code the old one passed. Turn off the new check by name in `.golangci.yml` with a comment, or fix the code; do not leave a red `task dev:lint`.
- The scenario `value-of-this-line` in the lint-config test in `.github/scripts/` proves the embedded schema is the one of the pinned line. On a minor move, change it to a value the new line added.
- If a release changes `config verify` so that it needs the network or drops its offline check, the check fails on the bump PR and needs a new design, never a dropped check.
- **The plugin version:** each plugin of the custom-gcl config names a version `vX.Y.Z`; `latest`, a branch name or a missing version fails `task dev:lint:config`. To move a plugin, read its newest version (`go list -m -versions <module>`), put it in the `version:` line of that plugin, then run `task dev:lint:config dev:lint`. A move is then a commit that a reviewer sees.
- Installing the linter needs the network (the Go module proxy and the plugin build), and `task dev:lint*` reinstalls it on every run. Only the configuration check is offline: with the linter in `bin/`, `GOLANGCI_LINT=bin/golangci-lint bash .github/scripts/lint-config-check.sh` runs without a network.

## Moving the digest of an image

Each image of a `Dockerfile` `FROM` line and of a workflow `services` or `container` entry is written as `<name>:<tag>@sha256:<digest>`, where the digest is that of the image index (the multi-platform list), never of one platform's manifest. `task workflows:scan:test` holds the form.

- The two base images of the `Dockerfile`: the `docker` entry of `.github/dependabot.yml` moves the digest, weekly, with a cooldown of seven days.
- The registry image of the workflow services in `.github/workflows/test.yml` and `release.yml`: Dependabot's `docker` ecosystem reads Dockerfiles and Kubernetes manifests, not workflow files, so this digest moves by hand, in both files at once. Read the new digest with `skopeo inspect --raw docker://docker.io/library/registry:2 | sha256sum`, and check that the raw document is an index (`mediaType` of an index, a `manifests` list with `linux/amd64` and `linux/arm64`).
- The devcontainer image is `golang:` followed by the version of the `go` line of `go.mod`. A Go bump in `go.mod` moves it by hand, and `task workflows:scan:test` fails when the two differ.

## Pitfalls

- A relative `KUBEBUILDER_ASSETS` makes envtest suites fail to find the binaries.
- Editing `.golangci-lint-version` without the custom-gcl config fails `task dev:lint:config`.
- `config verify` does not check linter names: `nosuchlinter` in `enable` passes it, and `golangci-lint run` refuses it.
- Registry-backed specs skip silently without `CUE_REGISTRY` outside PR CI; check the skip count.

## Check before you finish

- [ ] `task dev:fmt dev:vet dev:test` pass after a Go change.
- [ ] `task dev:lint` passes for a non-trivial change.
- [ ] After a linter move, `task dev:lint:config dev:lint:config:test dev:lint` pass.
- [ ] You said whether e2e ran or was skipped.
