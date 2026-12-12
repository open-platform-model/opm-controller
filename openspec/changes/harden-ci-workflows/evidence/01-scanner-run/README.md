# The scanner on today's tree

Run on 2026-12-12 on `origin/main` at commit `55ca83e6`, with zizmor 1.33.1 from the release file
`zizmor-x86_64-unknown-linux-gnu.tar.gz` (sha256
`3e6a301c7a820a2501915f5a9de8c0486da82bdec7965f068477538a98743d43`, checked before extraction).
The command was `zizmor --offline --no-progress --color never .` and the same with
`--persona pedantic` and `--persona auditor`.

Files: `regular-before.txt` and `regular-before.exit` (the default level, exit 14),
`pedantic-before.txt`, `auditor-before.txt`.

## The default level: 29 findings

| Audit | Count | Where |
| --- | --- | --- |
| `artipacked` | 16 | `cascade-task.yml:37`, `controller-module.yml:37`, `image-pr.yml:32`, `lint.yml:23`, `module-deps.yml:178`, `module-image.yml:131`, `publish-fixtures.yml:50`, `release.yml:198`, `:354`, `:462`, `:617`, `:705`, `:785`, `test-e2e.yml:56`, `:118`, `test.yml:41` |
| `github-app` | 4 | `release.yml:74`, `:174`, `module-deps.yml:173`, `module-image.yml:126` |
| `unpinned-uses` | 4 | `docs.yml:66`, `:77`, `:88`, `release.yml:445` (the docs-kit workflow at `v0.7.1`) |
| `template-injection` | 2 | `publish-fixtures.yml:76`, `release.yml:374` |
| `dangerous-triggers` | 1 | `cascade-gates.yml:12` |
| `dependabot-cooldown` | 1 | `dependabot.yml:20` (the `gomod` entry) |
| `self-repository` | 1 | `release.yml:809` (`uses: ./.github/workflows/module-image.yml`) |

The scanner reports sixteen checkouts; the list that this change started from named fourteen. The
`self-repository` finding was not on that list; the audit is newer than the list.

## What the default level does not report

The pedantic level adds two `unpinned-images` findings (the `registry:2` services of `test.yml`
and `release.yml`), eight `concurrency-limits`, ten `undocumented-permissions` and three more
`template-injection` notes. So the default scan does not hold an image to a digest. The scan also
does not read `Dockerfile`, `.custom-gcl.yml` or `.devcontainer/devcontainer.json`.
