#!/usr/bin/env bash
# Check on the throwaway copy: fixture trees inside the repo. A scan of the
# root does not read them, a scan of one fixture reports its finding, and a
# fixture is scanned under the config of the root.
# Usage: fixture-check.sh <copy of the tree> <zizmor binary>
set -uo pipefail
cd "$1" || exit 2
Z=$2
T=.tasks/workflows-scan/testdata
mk() { mkdir -p "$T/$1/.github/workflows"; cat >"$T/$1/.github/workflows/$2"; }

mk stored-credential ci.yml <<'YAML'
name: ci
on: pull_request
permissions: {}
jobs:
  build:
    runs-on: ubuntu-latest
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
YAML
mk app-token ci.yml <<'YAML'
name: ci
on: pull_request
permissions: {}
jobs:
  build:
    runs-on: ubuntu-latest
    permissions: {}
    steps:
      - uses: actions/create-github-app-token@64ab729a6294000f5aa4a4bc0b73d1f32bc45510 # v3.3.0
        with:
          client-id: ${{ vars.ID }}
          private-key: ${{ secrets.KEY }}
YAML
mk script-text ci.yml <<'YAML'
name: ci
on: pull_request
permissions: {}
jobs:
  build:
    runs-on: ubuntu-latest
    permissions: {}
    steps:
      - run: echo "${{ github.actor }}"
YAML
mk workspace-path ci.yml <<'YAML'
name: ci
on: pull_request
permissions: {}
jobs:
  call:
    permissions: {}
    uses: ./.github/workflows/other.yml
YAML
mk self-path ci.yml <<'YAML'
name: ci
on: pull_request
permissions: {}
jobs:
  call:
    permissions: {}
    uses: $/.github/workflows/other.yml
YAML
mk docs-kit-tag docs.yml <<'YAML'
name: docs
on: pull_request
permissions: {}
jobs:
  docs:
    permissions:
      contents: read
    uses: open-platform-model/docs-kit/.github/workflows/publish.yml@v0.7.1
YAML
mk gates cascade-gates.yml <<'YAML'
name: gates
on: pull_request_target
permissions: {}
jobs:
  gates:
    runs-on: ubuntu-latest
    permissions: {}
    steps:
      - run: echo ok
YAML
mk other-target other.yml <<'YAML'
name: other
on: pull_request_target
permissions: {}
jobs:
  gates:
    runs-on: ubuntu-latest
    permissions: {}
    steps:
      - run: echo ok
YAML

"$Z" --offline --no-progress --color never . >/dev/null 2>&1
echo "scan of the root with the fixtures in place: exit $?"
for c in stored-credential app-token script-text workspace-path self-path docs-kit-tag gates other-target; do
  out=$("$Z" --offline --no-progress --color never "$T/$c" 2>&1)
  rc=$?
  audits=$(printf '%s\n' "$out" | grep -oE '^(error|warning|help|info)\[[a-z-]+\]' | sort -u | tr '\n' ' ')
  echo "fixture $c: exit $rc ${audits}"
done
rm -rf .tasks/workflows-scan
