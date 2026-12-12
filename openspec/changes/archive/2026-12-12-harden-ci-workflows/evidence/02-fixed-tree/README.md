# A trial of the planned edits on a throwaway copy

Made on 2026-12-12 on a copy of `origin/main` at `55ca83e6`, outside the worktree. Nothing of it
was committed to the repository, and nothing was run against GitHub.

Files: `proposed-edits.diff.txt` (the edits under `.github/` and `hack/`), `scan-after.txt`
(default level), `scan-after-pedantic.txt`, `wiring-check.txt`, `bot-pr.txt`,
`push-remote-check.sh`, `fixtures.txt`, `fixture-check.sh`, `tasks.txt`, `task-trial.sh`,
`workflows.yaml.txt`.

## What the trial shows

1. With the edits and the config, the default scan reports nothing and exits 0. The config holds
   two exceptions: the pin policy `ref-pin` for `open-platform-model/docs-kit/*`, and the ignore of
   `dangerous-triggers` for `cascade-gates.yml`.
2. The scanner's own fix mode (`--fix=all`) adds `persist-credentials: false` to all sixteen
   checkouts and a cooldown to the `gomod` entry. It does not move a token out of script text and
   it does not name a permission of an App token: those edits were made by hand.
3. The pedantic level still reports the two `registry:2` services after the edits of the trial,
   which left the images as they are. The default level never reports them.
4. **The module image call that passes the key by name is refused by the wiring check.** With
   `secrets: RELEASE_APP_PRIVATE_KEY: ...` on the `module-image-pr` job, the check prints
   "release key readers without environment: release: expected [], got
   [release.yml:module-image-pr]" and exits 1. The check counts every job that names the key as a
   reader, and a calling job cannot declare an Environment. The check script is a byte copy of the
   script of the `.github` repository, so this repository cannot change it.
5. With the release job starting `module-image.yml` by dispatch (`gh workflow run`, the grant
   `actions: write`, the default workflow token) and `workflow_call` gone, the wiring check passes
   and the scan reports nothing. The `self-repository` finding is gone with the call.
6. The wiring check passes with three scanner steps in the `Lint` job after the step
   "docs-kit pins agree". They stand after the step "Verify the cascade wiring", as the wiring
   config asks.
7. `bot-pr.sh` with a push target of its own (`PUSH_REMOTE`, default: the fetch remote) passes its
   eight existing cases unchanged. With a clone whose `origin` cannot be pushed to, the script
   fails without `PUSH_REMOTE` (exit 128) and pushes through it when it is set, for a new branch
   and for the rebuild of a bot-only branch.
8. Fixture trees under `.tasks/workflows-scan/testdata/` do not show in a scan of the repository
   root. A scan of one fixture reports its audit: `artipacked` for a checkout that stores its
   credential, `github-app` for an App token with no permission, `template-injection` for an
   expression in script text, `self-repository` for a `./` call, `dangerous-triggers` for
   `pull_request_target` in a file that is not `cascade-gates.yml`. The docs-kit tag and the
   cascade gates file pass.

9. The three tasks work from an included task file, `.tasks/workflows.yaml` (`workflows.yaml.txt`,
   `tasks.txt`, `task-trial.sh`; Task 3.52.0 on this machine, CI installs 3.54.0). The scan task
   passes on the copy, fails before the scan with a scanner of another version and names the
   install task, and reports the audit of a fixture tree that is given as `DIR`. The install task
   leaves the binary when the archive matches the sha256, and extracts nothing when it differs. A
   value of `ZIZMOR_SHA256` on the command line takes the place of the pin for one call.

## Not shown by the trial

No workflow ran on GitHub. The trial does not show that a dispatch from the release run starts
`module-image.yml`, or that the two bot jobs push with the token in the URL.
